# `docs/plans/` — Implementation Plans

> Samo loyihasi uchun implementation plan'lari shu yerda saqlanadi.

---

## 1. Maqsad

Plan — ADR va DESIGN hujjatlari o'rtasidagi qatlam. ADR **nega** va **nimani** aytadi; Plan **qanday qilib** va **qaysi
tartibda**'ni aniq qiladi.

Plan quyidagilar uchun ishlatiladi:

- **Executor agent** (yoki engineer) uchun noaniqliksiz, qaror qilish majburiyatisiz ishlab chiqish yo'riqnomasi
- **Review** — ishni boshlashdan oldin skoupni tasdiqlash
- **Progress tracking** — har task checkbox, acceptance criteria
- **Post-mortem** — ish tugagach, haqiqiy vs rejalashtirilgan farq hujjatlashtiriladi

---

## 2. Struktura

```
docs/plans/
├── README.md                          # ushbu fayl — konvensiya va indeks
├── milestones/                        # MVP-ROADMAP.md dagi milestone'lar
│   ├── m1-foundation.md
│   ├── m2-reverse-proxy-core.md       # (keyinchalik)
│   ├── m3-balancer-algorithms.md
│   ├── m4-health-tls.md
│   └── m5-observability-hot-reload.md
└── tasks/                             # ad-hoc task plan'lari (bir martalik)
    └── YYYY-MM-DD-<slug>.md           # masalan: 2026-06-12-fasthttp-spike.md
```

### 2.1 `milestones/`

Har milestone uchun bitta fayl. Long-lived — milestone tugamaguncha saqlanadi va yangilanadi. Fayl nomi:
`m<N>-<kebab-slug>.md`.

### 2.2 `tasks/`

Milestone doirasiga kirmaydigan bir martalik ishlar: spike, research, refactor, bug investigation. Fayl nomi:
`YYYY-MM-DD-<kebab-slug>.md` (sana prefiksi chronological sort uchun).

---

## 3. Plan yozish konvensiyasi

Har plan **majburiy** quyidagi bo'limlarga ega:

1. **Frontmatter** — Status, Sana, Muallif, Bog'liq hujjatlar (ADR, DESIGN, roadmap)
2. **Overview** — maqsad, scope, out-of-scope, acceptance
3. **Prerequisites** — executor boshlashdan oldin tekshirishi kerak bo'lgan sharlar (tool versiyalari, oldingi milestone
   status)
4. **Task breakdown** — tartibli task ro'yxati; har task uchun:
    - **Goal:** task bir jumlada
    - **Inputs:** kerak bo'lgan fayllar, qaror natijalari (ADR'lardan)
    - **Steps:** aniq qadamlar — executor uchun noaniqliksiz
    - **Files:** yaratilgan/o'zgartirilgan fayllar ro'yxati
    - **Dependencies:** oldin bajarilishi shart bo'lgan task'lar (task ID bilan)
    - **Acceptance:** qachon tayyor deb hisoblash mumkinligi
5. **Deliverables checklist** — milestone tayyorligi sanoq ro'yxati
6. **Verification** — end-to-end test qadamlari
7. **Risks & escalation** — qachon planni to'xtatib, foydalanuvchiga murojaat qilish kerak
8. **References** — ADR, DESIGN, external linklar

### 3.1 Noaniqliksiz yozish qoidalari

- Har qaror **oldindan** planda yozilgan bo'lsin — "choose X or Y" yoki "evaluate" kabi iboralar plan'da emas, ADR'da
  yoki plan'ning **Prerequisites**'ida hal qilingan bo'lsin
- **Versiyalar pinned:** tool (Go, golangci-lint, koanf) aniq versiya yoki "latest stable v2" kabi explicit range
- **Default qiymatlar belgilangan:** timeout, port, log level — har biri aniq raqam/string
- **Fayl yo'llari to'liq:** `internal/config/config.go`, nisbiy nom emas
- **Function signature'lar ko'rsatilgan:** agar API yangi, signature planda yozilgan
- **Test talabi aniq:** "unit test yozing" emas, "table test with N cases covering X, Y, Z"

### 3.2 Escalation

Executor quyidagi hollarda **to'xtatib foydalanuvchiga murojaat qiladi** (plan'ning Risks bo'limida qayd etiladi):

- Plan'da yozilmagan qaror talab etilsa (yangi dep, yangi fayl struktura, yangi config key)
- Prerequisite shart bajarilmagan bo'lsa (masalan: oldingi milestone acceptance fail)
- Acceptance criteria bajarilishi uchun ADR bilan kelishilmagan o'zgarish kerak bo'lsa

---

## 4. Plan lifecycle

```
Draft → Approved → In Progress → Completed → Archived
                                        ↓
                                    Post-mortem
```

- **Draft:** muallif yozyapti, review'ga qo'yilmagan
- **Approved:** foydalanuvchi tasdiqlagan, executor boshlashi mumkin
- **In Progress:** bajarish davomida task checkbox'lar belgilanadi
- **Completed:** barcha acceptance bajarilgan
- **Archived:** keyingi milestone'ga o'tilgach, `Status: Archived` qo'yiladi (fayl o'chirilmaydi — tarix uchun)

Status frontmatter'ning birinchi qatorida aniq ko'rsatiladi.

---

## 5. Plan vs ADR farqi

|              | ADR                                    | Plan                                              |
|--------------|----------------------------------------|---------------------------------------------------|
| Maqsad       | Qaror: nima, nega                      | Bajarish: qanday, qachon, qaysi tartibda          |
| Umri         | Uzoq muddatli (supersede bo'lmaguncha) | Qisqa muddatli (milestone yoki task davomiyligi)  |
| O'zgartirish | Yangi ADR yozib supersede              | To'g'ridan-to'g'ri yangilanadi                    |
| Joy          | `docs/adr/NNNN-title.md`               | `docs/plans/milestones/` yoki `docs/plans/tasks/` |
| O'quvchi     | Future engineer, diplom rahbari        | Executor (bot yoki odam), reviewer                |

**Qoida:** Plan ichida qaror qabul qilmaydi — qaror ADR'ga o'tadi. Plan faqat qabul qilingan qarorlarni bajaradi.

---

## 6. Indeks

| Milestone                       | Fayl                                                       | Status      |
|---------------------------------|------------------------------------------------------------|-------------|
| M1 — Foundation                 | [milestones/m1-foundation.md](milestones/m1-foundation.md) | Approved    |
| M2 — Reverse proxy core         | [milestones/m2-reverse-proxy-core.md](milestones/m2-reverse-proxy-core.md) | Approved    |
| M3 — Balancer algorithms        | [milestones/m3-balancer-algorithms.md](milestones/m3-balancer-algorithms.md) | Approved    |
| M4 — Health + TLS + shutdown    | [milestones/m4-health-tls-shutdown.md](milestones/m4-health-tls-shutdown.md) | Approved    |
| M5 — Observability + hot reload | [milestones/m5-observability-hot-reload.md](milestones/m5-observability-hot-reload.md) | Completed   |

Ad-hoc task plan'lari: `tasks/` papkasida sana tartibida.
