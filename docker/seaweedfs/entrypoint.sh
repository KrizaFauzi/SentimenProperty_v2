#!/bin/sh
# Tulis konfigurasi identitas S3 dari env, lalu jalankan SeaweedFS (master+volume+filer+s3).
set -eu

: "${S3_ACCESS_KEY:?S3_ACCESS_KEY wajib diisi}"
: "${S3_SECRET_KEY:?S3_SECRET_KEY wajib diisi}"

mkdir -p /etc/seaweedfs
cat > /etc/seaweedfs/s3.json <<JSON
{
  "identities": [
    {
      "name": "app",
      "credentials": [
        { "accessKey": "${S3_ACCESS_KEY}", "secretKey": "${S3_SECRET_KEY}" }
      ],
      "actions": ["Admin", "Read", "Write", "List", "Tagging"]
    }
  ]
}
JSON

# Volume 1 GB (bawaan 30 GB) dan maks 100 volume. Bawaannya hanya ~10 volume, padahal tiap bucket (collection)
# langsung mengambil beberapa volume, sehingga bucket baru gagal menulis "No writable volumes". Volume tidak
# dialokasikan di muka: disk hanya terpakai sebesar data yang ditulis.
exec weed server -dir=/data -master.volumeSizeLimitMB=1024 -volume.max=100 -s3 -s3.port=8333 -s3.config=/etc/seaweedfs/s3.json
