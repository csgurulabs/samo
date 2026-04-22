# Samo — Demo

> Docker Compose bilan Samo + 3 backend'ni lokal'da ishga tushirish, round robin distribution'ni
> `curl` orqali ko'rish. M2 milestone darajasi — health check hali yo'q.

## 1. Talablar

- Docker Engine ≥ 24.0
- Docker Compose v2 ≥ 2.20 (`docker compose version` tekshirish)
- Host'da 8080 port bo'sh

## 2. Ishga tushirish

    git clone https://github.com/techgurulabs/samo.git
    cd samo
    make demo-up

`make demo-up` samo image'ni lokal build qiladi (birinchi safar ~1-2 daqiqa), keyin
`samo` + `backend-1..3` container'larini foydalaydi.

Container'lar statusini tekshirish:

    docker compose -f deployments/docker/compose.yaml ps

Hammasi `Up` bo'lishi kerak.

## 3. Self-check

    curl -fsS http://127.0.0.1:8080/healthz

Kutilgan javob:

    {"status":"ok"}

`/healthz` — Samo'ning o'zining lokal endpointi, backend'ga uzatilmaydi.

## 4. Round robin distribution

9 marta root path'ga so'rov yuborib, har backend'dan 3 tadan javob kutiladi:

    for i in $(seq 1 9); do curl -s http://127.0.0.1:8080/; done | sort | uniq -c

Kutilgan natija (tartib farq qiladi):

        3 backend-1
        3 backend-2
        3 backend-3

## 5. Backend o'chirish (M2 cheklovi)

M2'da health check yo'q — shuning uchun Samo o'chgan backend'ni baribir rotatsiyada qoldiradi
va dial xatosi `502 Bad Gateway` sifatida javob beradi.

    docker compose -f deployments/docker/compose.yaml stop backend-2

Yana 9 ta so'rov yuboring:

    for i in $(seq 1 9); do
      curl -s -o /dev/null -w "%{http_code} " http://127.0.0.1:8080/
    done
    echo

Kutilgan: `200 200 502 200 200 502 200 200 502` (tartib joylashuvga qarab) — ~33% 502.

M4 milestone'da active health check qo'shilgach, bu xatti-harakat tuziladi: o'chgan backend
rotatsiyadan chiqariladi.

Backend'ni qaytarish:

    docker compose -f deployments/docker/compose.yaml start backend-2

## 6. Log'larni ko'rish

    make demo-logs

Samo JSON log chiqaradi (`telemetry.log.format: json`). Samo log'larida "pool and balancer ready"
va har upstream xatosi ko'rinadi.

## 7. Tozalash

    make demo-down

Container'lar va volumlar o'chiriladi.

## 8. Qo'shimcha

- Konfig: [`deployments/docker/samo.yaml`](../deployments/docker/samo.yaml)
- Stack: [`deployments/docker/compose.yaml`](../deployments/docker/compose.yaml)
- Dockerfile: [`deployments/docker/Dockerfile`](../deployments/docker/Dockerfile)
- Arxitektura: [`docs/DESIGN.md`](DESIGN.md)
