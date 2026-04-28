variable "environment"      { type = string }
variable "vpc_id"           { type = string }
variable "private_subnets"  { type = list(string) }
variable "db_password"      { type = string; sensitive = true }
variable "allowed_sg_id"    { type = string }

resource "aws_security_group" "rds" {
  name   = "rds-${var.environment}"
  vpc_id = var.vpc_id

  ingress {
    from_port       = 5432
    to_port         = 5432
    protocol        = "tcp"
    security_groups = [var.allowed_sg_id]
  }
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
  tags = { Name = "sg-rds-${var.environment}" }
}

resource "aws_db_subnet_group" "main" {
  name       = "firewall-${var.environment}"
  subnet_ids = var.private_subnets
  tags       = { Name = "db-subnet-group-${var.environment}" }
}

resource "aws_db_parameter_group" "postgres16" {
  name   = "firewall-pg16-${var.environment}"
  family = "postgres16"

  parameter {
    name  = "log_connections"
    value = "1"
  }
  parameter {
    name  = "log_statement"
    value = "ddl"
  }
}

resource "aws_db_instance" "postgres" {
  identifier = "bias-firewall-${var.environment}"

  engine         = "postgres"
  engine_version = "16.3"
  instance_class = "db.t3.medium"

  db_name  = "firewall"
  username = "firewall"
  password = var.db_password

  db_subnet_group_name   = aws_db_subnet_group.main.name
  vpc_security_group_ids = [aws_security_group.rds.id]
  parameter_group_name   = aws_db_parameter_group.postgres16.name

  allocated_storage     = 50
  max_allocated_storage = 500
  storage_type          = "gp3"
  storage_encrypted     = true

  backup_retention_period = 30
  backup_window           = "03:00-04:00"
  maintenance_window      = "sun:04:00-sun:05:00"

  deletion_protection       = true
  skip_final_snapshot       = false
  final_snapshot_identifier = "firewall-${var.environment}-final"

  performance_insights_enabled = true

  tags = { Environment = var.environment }
}

output "db_endpoint" { value = aws_db_instance.postgres.endpoint }
output "db_name"     { value = aws_db_instance.postgres.db_name }
output "rds_sg_id"   { value = aws_security_group.rds.id }
