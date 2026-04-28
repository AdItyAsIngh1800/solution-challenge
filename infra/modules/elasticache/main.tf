variable "environment"     { type = string }
variable "vpc_id"          { type = string }
variable "private_subnets" { type = list(string) }
variable "allowed_sg_id"   { type = string }

resource "aws_security_group" "redis" {
  name   = "redis-${var.environment}"
  vpc_id = var.vpc_id

  ingress {
    from_port       = 6379
    to_port         = 6379
    protocol        = "tcp"
    security_groups = [var.allowed_sg_id]
  }
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
  tags = { Name = "sg-redis-${var.environment}" }
}

resource "aws_elasticache_subnet_group" "main" {
  name       = "firewall-${var.environment}"
  subnet_ids = var.private_subnets
}

resource "aws_elasticache_parameter_group" "redis7" {
  name   = "firewall-redis7-${var.environment}"
  family = "redis7"

  parameter {
    name  = "maxmemory-policy"
    value = "allkeys-lru"
  }
}

resource "aws_elasticache_cluster" "redis" {
  cluster_id           = "firewall-${var.environment}"
  engine               = "redis"
  engine_version       = "7.1"
  node_type            = "cache.t3.micro"
  num_cache_nodes      = 1
  parameter_group_name = aws_elasticache_parameter_group.redis7.name
  subnet_group_name    = aws_elasticache_subnet_group.main.name
  security_group_ids   = [aws_security_group.redis.id]

  snapshot_retention_limit = 7
  snapshot_window          = "05:00-06:00"

  tags = { Environment = var.environment }
}

output "redis_endpoint" { value = aws_elasticache_cluster.redis.cache_nodes[0].address }
output "redis_port"     { value = aws_elasticache_cluster.redis.cache_nodes[0].port }
output "redis_sg_id"    { value = aws_security_group.redis.id }
