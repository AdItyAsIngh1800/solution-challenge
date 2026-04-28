terraform {
  required_version = ">= 1.7"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
  }
  backend "s3" {
    bucket         = "bias-firewall-tfstate-eu"
    key            = "eu-west-1/terraform.tfstate"
    region         = "eu-west-1"
    encrypt        = true
    dynamodb_table = "bias-firewall-tflock"
  }
}

provider "aws" {
  region = "eu-west-1"
  default_tags {
    tags = {
      Project     = "bias-firewall"
      Environment = local.env
      ManagedBy   = "terraform"
      DataRegion  = "EU"
    }
  }
}

locals {
  env    = "production-eu"
  region = "eu-west-1"
}

module "vpc" {
  source      = "../../modules/vpc"
  region      = local.region
  environment = local.env
  cidr_block  = "10.1.0.0/16"
}

module "alb" {
  source          = "../../modules/alb"
  environment     = local.env
  vpc_id          = module.vpc.vpc_id
  public_subnets  = module.vpc.public_subnets
  certificate_arn = var.certificate_arn
}

module "rds" {
  source          = "../../modules/rds"
  environment     = local.env
  vpc_id          = module.vpc.vpc_id
  private_subnets = module.vpc.private_subnets
  db_password     = var.db_password
  allowed_sg_id   = module.ecs.ecs_tasks_sg_id
}

module "elasticache" {
  source          = "../../modules/elasticache"
  environment     = local.env
  vpc_id          = module.vpc.vpc_id
  private_subnets = module.vpc.private_subnets
  allowed_sg_id   = module.ecs.ecs_tasks_sg_id
}

module "ecs" {
  source              = "../../modules/ecs"
  environment         = local.env
  region              = local.region
  vpc_id              = module.vpc.vpc_id
  private_subnets     = module.vpc.private_subnets
  target_group_arn    = module.alb.target_group_arn
  alb_security_group  = module.alb.alb_security_group
  ecr_image_uri       = var.ecr_image_uri
  desired_count       = 2
}

variable "certificate_arn" { type = string }
variable "db_password"     { type = string; sensitive = true }
variable "ecr_image_uri"   { type = string }

output "alb_dns_name"    { value = module.alb.alb_dns_name }
output "db_endpoint"     { value = module.rds.db_endpoint }
output "redis_endpoint"  { value = module.elasticache.redis_endpoint }
