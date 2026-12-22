"""Konfigurasi layanan ML dari environment variable."""

from functools import lru_cache

from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(extra="ignore")

    redis_url: str
    s3_endpoint: str
    s3_region: str = "us-east-1"
    s3_access_key: str
    s3_secret_key: str
    s3_bucket_models: str = "models"
    job_status_ttl_seconds: int = 604800
    job_claim_idle_seconds: int = 300
    job_max_attempts: int = 3
    # Unduh model Hugging Face (job download_hf_model).
    hf_endpoint: str = "https://huggingface.co"
    # Folder sementara unduhan; None = bawaan sistem (/tmp).
    hf_tmp_dir: str | None = None


@lru_cache
def get_settings() -> Settings:
    return Settings()
