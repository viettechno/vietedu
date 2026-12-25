# PostgreSQL kèm pgBackRest: PostgreSQL gọi pgBackRest để gửi từng đoạn WAL, nên hai thứ phải nằm chung image.
FROM postgres:19.0

# Kho gói của PostgreSQL có sẵn trong image gốc. 2.60.2 là bản tối thiểu đã thử với PostgreSQL 19.0.
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates pgbackrest \
    && rm -rf /var/lib/apt/lists/* \
    && dpkg --compare-versions "$(pgbackrest version | cut -d' ' -f2)" ge 2.60.2

COPY pgbackrest.conf /etc/pgbackrest/pgbackrest.conf
