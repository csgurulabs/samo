# Samo — load test skeleton

Minimal vegeta-based baseline. M3 skelet — kengaytirilgan stsenariylar keyingi milestone'larda.

## Talablar

- Samo + 3 ta backend ishga tushgan bo'lsin. Eng oson yo'l:

      make demo-up

- `vegeta` CLI (go install github.com/tsenart/vegeta/v12@latest)

## Ishga tushirish

    make load-test

## Parametrlar

Default: 500 qps, 30 soniya, `GET /`. O'zgartirish:

    RATE=1000 DURATION=60s make load-test

## Natija

`docs/benchmarks/m3.md` faylida baseline hujjatlashtirilgan. Har run natijasi stdout'ga va
`test/load/results/` papkasiga yoziladi (gitignored).
