# Samo — load test

Minimal vegeta-based baseline.

## Talablar

- Samo + 3 ta backend ishga tushgan bo'lsin. Eng oson yo'l:

      make demo-up

- `vegeta` CLI (go install github.com/tsenart/vegeta/v12@latest)

## Ishga tushirish

    make load-test

M5 baseline stsenariy:

    make demo-up
    make load-test   # RATE=500 DURATION=30s default
    make demo-down

## Parametrlar

Default: 500 qps, 30 soniya, `GET /`. O'zgartirish:

    RATE=1000 DURATION=60s make load-test

## Natija

`docs/benchmarks/m5.md` faylida M5 baseline hujjatlashtiriladi. Har run natijasi stdout'ga va
`test/load/results/` papkasiga yoziladi (gitignored).
