variable "environment"   { type = string }
variable "region"        { type = string }
variable "db_password"   { type = string; sensitive = true }
variable "db_endpoint"   { type = string }
variable "redis_endpoint"{ type = string }
variable "redis_port"    { type = number }
variable "clerk_secret"  { type = string; sensitive = true }
variable "clerk_pub_key" { type = string }
variable "webhook_secret"{ type = string; sensitive = true }

locals {
  secret_prefix = "bias-firewall/${var.environment}"
  param_prefix  = "/bias-firewall/${var.environment}"
}

resource "aws_secretsmanager_secret" "db_url" {
  name                    = "${local.secret_prefix}/db-url"
  description             = "PostgreSQL connection URL for the firewall API"
  recovery_window_in_days = 7
}

resource "aws_secretsmanager_secret_version" "db_url" {
  secret_id = aws_secretsmanager_secret.db_url.id
  secret_string = jsonencode({
    url = "postgres://firewall:${var.db_password}@${var.db_endpoint}/firewall?sslmode=require&pool_max_conns=20"
  })
}

resource "aws_secretsmanager_secret" "redis_url" {
  name                    = "${local.secret_prefix}/redis-url"
  description             = "Redis connection URL for rule caching and idempotency"
  recovery_window_in_days = 7
}

resource "aws_secretsmanager_secret_version" "redis_url" {
  secret_id = aws_secretsmanager_secret.redis_url.id
  secret_string = jsonencode({
    url = "redis://${var.redis_endpoint}:${var.redis_port}/0"
  })
}

resource "aws_secretsmanager_secret" "clerk_secret" {
  name                    = "${local.secret_prefix}/clerk-secret"
  description             = "Clerk secret key for JWT validation"
  recovery_window_in_days = 7
}

resource "aws_secretsmanager_secret_version" "clerk_secret" {
  secret_id     = aws_secretsmanager_secret.clerk_secret.id
  secret_string = jsonencode({ key = var.clerk_secret })
}

resource "aws_secretsmanager_secret" "webhook_secret" {
  name                    = "${local.secret_prefix}/webhook-signing-secret"
  description             = "HMAC secret for signing outbound webhook payloads"
  recovery_window_in_days = 7
}

resource "aws_secretsmanager_secret_version" "webhook_secret" {
  secret_id     = aws_secretsmanager_secret.webhook_secret.id
  secret_string = jsonencode({ secret = var.webhook_secret })
}

# Non-sensitive config in Parameter Store
resource "aws_ssm_parameter" "app_env" {
  name  = "${local.param_prefix}/APP_ENV"
  type  = "String"
  value = var.environment
}

resource "aws_ssm_parameter" "clerk_pub_key" {
  name  = "${local.param_prefix}/CLERK_PUBLIC_KEY"
  type  = "String"
  value = var.clerk_pub_key
}

resource "aws_ssm_parameter" "idempotency_ttl" {
  name  = "${local.param_prefix}/IDEMPOTENCY_TTL_SECONDS"
  type  = "String"
  value = "60"
}

resource "aws_ssm_parameter" "rule_cache_ttl" {
  name  = "${local.param_prefix}/RULE_CACHE_TTL_SECONDS"
  type  = "String"
  value = "60"
}

resource "aws_ssm_parameter" "latency_budget_ms" {
  name  = "${local.param_prefix}/LATENCY_BUDGET_MS"
  type  = "String"
  value = "50"
}

resource "aws_ssm_parameter" "review_queue_sla_hours" {
  name  = "${local.param_prefix}/REVIEW_QUEUE_SLA_HOURS"
  type  = "String"
  value = "4"
}

output "db_url_secret_arn"      { value = aws_secretsmanager_secret.db_url.arn }
output "redis_url_secret_arn"   { value = aws_secretsmanager_secret.redis_url.arn }
output "clerk_secret_arn"       { value = aws_secretsmanager_secret.clerk_secret.arn }
output "webhook_secret_arn"     { value = aws_secretsmanager_secret.webhook_secret.arn }
