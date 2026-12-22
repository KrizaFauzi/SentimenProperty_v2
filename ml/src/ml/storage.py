"""Akses object storage (SeaweedFS) lewat API S3."""

from collections.abc import Callable
from pathlib import Path
from typing import Protocol

import boto3
from botocore.config import Config

from ml.config import Settings


class Storage(Protocol):
    def get_object(self, bucket: str, key: str) -> bytes: ...

    def download_file(self, bucket: str, key: str, path: Path) -> None: ...

    def put_object(self, bucket: str, key: str, body: bytes) -> None: ...

    def upload_file(
        self, bucket: str, key: str, path: Path, on_bytes: Callable[[int], None]
    ) -> None: ...

    def delete_prefix(self, bucket: str, prefix: str) -> None: ...


class S3Storage:
    def __init__(self, settings: Settings) -> None:
        self._client = boto3.client(
            "s3",
            endpoint_url=settings.s3_endpoint,
            region_name=settings.s3_region,
            aws_access_key_id=settings.s3_access_key,
            aws_secret_access_key=settings.s3_secret_key,
            config=Config(s3={"addressing_style": "path"}),
        )

    def get_object(self, bucket: str, key: str) -> bytes:
        return self._client.get_object(Bucket=bucket, Key=key)["Body"].read()

    def download_file(self, bucket: str, key: str, path: Path) -> None:
        self._client.download_file(bucket, key, str(path))

    def put_object(self, bucket: str, key: str, body: bytes) -> None:
        self._client.put_object(Bucket=bucket, Key=key, Body=body)

    def upload_file(
        self, bucket: str, key: str, path: Path, on_bytes: Callable[[int], None]
    ) -> None:
        """Unggah file besar (multipart otomatis); on_bytes dipanggil tiap potongan terkirim."""
        self._client.upload_file(str(path), bucket, key, Callback=on_bytes)

    def delete_prefix(self, bucket: str, prefix: str) -> None:
        """Hapus semua objek berawalan prefix (per 1000); kosong = tidak melakukan apa-apa."""
        pages = self._client.get_paginator("list_objects_v2").paginate(Bucket=bucket, Prefix=prefix)
        for page in pages:
            objs = [{"Key": o["Key"]} for o in page.get("Contents", [])]
            for i in range(0, len(objs), 1000):
                self._client.delete_objects(
                    Bucket=bucket, Delete={"Objects": objs[i : i + 1000], "Quiet": True}
                )
