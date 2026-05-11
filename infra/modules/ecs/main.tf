variable "environment"       { type = string }
variable "region"            { type = string }
variable "vpc_id"            { type = string }
variable "private_subnets"   { type = list(string) }
variable "target_group_arn"  { type = string }
variable "alb_security_group"{ type = string }
variable "ecr_image_uri"     { type = string }
variable "desired_count"     { type = number; default = 2 }

resource "aws_security_group" "ecs_tasks" {
  name   = "ecs-tasks-${var.environment}"
  vpc_id = var.vpc_id

  ingress {
    from_port       = 8080
    to_port         = 8080
    protocol        = "tcp"
    security_groups = [var.alb_security_group]
  }
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
  tags = { Name = "sg-ecs-${var.environment}" }
}

resource "aws_ecs_cluster" "main" {
  name = "bias-firewall-${var.environment}"

  setting {
    name  = "containerInsights"
    value = "enabled"
  }
}

resource "aws_iam_role" "ecs_task_execution" {
  name = "ecs-task-execution-${var.environment}"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Action    = "sts:AssumeRole"
      Effect    = "Allow"
      Principal = { Service = "ecs-tasks.amazonaws.com" }
    }]
  })
}

resource "aws_iam_role_policy_attachment" "ecs_task_execution" {
  role       = aws_iam_role.ecs_task_execution.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"
}

resource "aws_iam_role_policy" "secrets_access" {
  name = "secrets-access-${var.environment}"
  role = aws_iam_role.ecs_task_execution.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["secretsmanager:GetSecretValue", "ssm:GetParameters"]
      Resource = ["arn:aws:secretsmanager:${var.region}:*:secret:bias-firewall/${var.environment}/*",
                  "arn:aws:ssm:${var.region}:*:parameter/bias-firewall/${var.environment}/*"]
    }]
  })
}

resource "aws_cloudwatch_log_group" "api" {
  name              = "/ecs/bias-firewall-api-${var.environment}"
  retention_in_days = 30
}

resource "aws_ecs_task_definition" "api" {
  family                   = "bias-firewall-api-${var.environment}"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 512
  memory                   = 1024
  execution_role_arn       = aws_iam_role.ecs_task_execution.arn

  container_definitions = jsonencode([{
    name      = "api"
    image     = var.ecr_image_uri
    essential = true
    portMappings = [{ containerPort = 8080, protocol = "tcp" }]
    environment = [
      { name = "APP_ENV",  value = var.environment },
      { name = "APP_PORT", value = "8080" }
    ]
    secrets = [
      { name = "DATABASE_URL", valueFrom = "arn:aws:secretsmanager:${var.region}:*:secret:bias-firewall/${var.environment}/db-url" },
      { name = "REDIS_URL",    valueFrom = "arn:aws:secretsmanager:${var.region}:*:secret:bias-firewall/${var.environment}/redis-url" },
      # Env var name matches Clerk's SDK convention (CLERK_SECRET_KEY). The
      # Secrets Manager *secret* still ends with /clerk-secret to avoid a
      # cross-region rotation; a follow-up commit can rename the secret once
      # both deploys are off the legacy CLERK_SECRET name.
      { name = "CLERK_SECRET_KEY", valueFrom = "arn:aws:secretsmanager:${var.region}:*:secret:bias-firewall/${var.environment}/clerk-secret" }
    ]
    logConfiguration = {
      logDriver = "awslogs"
      options = {
        "awslogs-group"         = aws_cloudwatch_log_group.api.name
        "awslogs-region"        = var.region
        "awslogs-stream-prefix" = "api"
      }
    }
    healthCheck = {
      command     = ["CMD-SHELL", "wget -qO- http://localhost:8080/health || exit 1"]
      interval    = 15
      timeout     = 5
      retries     = 3
      startPeriod = 30
    }
  }])
}

resource "aws_ecs_service" "api" {
  name            = "bias-firewall-api"
  cluster         = aws_ecs_cluster.main.id
  task_definition = aws_ecs_task_definition.api.arn
  desired_count   = var.desired_count
  launch_type     = "FARGATE"

  network_configuration {
    subnets          = var.private_subnets
    security_groups  = [aws_security_group.ecs_tasks.id]
    assign_public_ip = false
  }

  load_balancer {
    target_group_arn = var.target_group_arn
    container_name   = "api"
    container_port   = 8080
  }

  deployment_circuit_breaker {
    enable   = true
    rollback = true
  }

  lifecycle {
    ignore_changes = [task_definition]
  }
}

resource "aws_appautoscaling_target" "api" {
  max_capacity       = 20
  min_capacity       = var.desired_count
  resource_id        = "service/${aws_ecs_cluster.main.name}/${aws_ecs_service.api.name}"
  scalable_dimension = "ecs:service:DesiredCount"
  service_namespace  = "ecs"
}

resource "aws_appautoscaling_policy" "cpu" {
  name               = "api-cpu-scaling-${var.environment}"
  policy_type        = "TargetTrackingScaling"
  resource_id        = aws_appautoscaling_target.api.resource_id
  scalable_dimension = aws_appautoscaling_target.api.scalable_dimension
  service_namespace  = aws_appautoscaling_target.api.service_namespace

  target_tracking_scaling_policy_configuration {
    predefined_metric_specification {
      predefined_metric_type = "ECSServiceAverageCPUUtilization"
    }
    target_value       = 60.0
    scale_in_cooldown  = 300
    scale_out_cooldown = 60
  }
}

output "ecs_cluster_name"  { value = aws_ecs_cluster.main.name }
output "ecs_service_name"  { value = aws_ecs_service.api.name }
output "ecs_tasks_sg_id"   { value = aws_security_group.ecs_tasks.id }
