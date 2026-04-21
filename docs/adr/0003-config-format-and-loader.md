# ADR-0003: Config format va loader — YAML + `koanf`

- **Status:** Proposed
- **Sana:** 2026-04-21
- **Muallif:** Bakhrom
- **Bog'liq:** `CLAUDE.md`, [`DESIGN.md §4.7`](../DESIGN.md), [`DESIGN.md §12`](../DESIGN.md), [`MVP-ROADMAP.md §3, §5.7`](../MVP-ROADMAP.md), [`ADR-0001`](0001-plugin-middleware-architecture.md)

---

## 1. Kontekst

Samo konfiguratsiyasi — bitta YAML fayl: listener, TLS, balancer algoritmi, backend pool, health check, middleware zanjiri, telemetry. `DESIGN.md §4.7`'da namunaviy sxema mavjud. Loader uchta funksiya bajarishi shart:

1. **Load:** fayl(lar)dan + env var'lardan o'qish, birlashtirish, default qiymatlar qo'yish
2. **Validate:** required field'lar, URL format, timeout qiymatlari, enum'lar
3. **Hot reload:** SIGHUP yoki fsnotify — aktiv so'rovlarni buzmasdan atomic swap (`DESIGN.md §4.7`, diff-aware)

ADR-0001 middleware arxitekturasi per-middleware config'ni `map[string]any`'dan struct'ga unmarshal qilishni talab qiladi (§3.5) — loader sub-tree'larni qayta unmarshal qila olishi kerak.

`CLAUDE.md` "Tanlovlar" bo'limi `koanf` yoki `viper`'ni taklif qilgan. Format sifatida YAML bir joyda implicit qabul qilingan (DESIGN §4.7, CLAUDE "Config format: YAML, deklarativ"), lekin formal hujjatlashtirilmagan.

### Talablar

1. **YAML parse** — CLAUDE.md'da deklarativ format sifatida belgilangan
2. **Env var overlay** — 12-factor'ga yaqin; secret va prod-specific qiymatlar (`SAMO_TLS_KEY=/run/secrets/...`)
3. **Multi-file merge** — base.yaml + override.yaml (keyinchalik env-specific config'lar uchun)
4. **Sub-tree Unmarshal** — `koanf.Unmarshal("middlewares.ratelimit", &cfg)` yoki ekvivalent — ADR-0001'ga bog'liq
5. **File watcher** — hot reload uchun fsnotify-based provider
6. **Validation** — struct tag yoki programmatic; fail-fast
7. **Kichik dependency footprint** — binary hajmi va supply-chain surface kam bo'lsin
8. **No global singleton** — test izolyatsiyasi va reload uchun instance-based API

### Cheklovlar

- MVP'da faqat bitta loader — fallback yo'q
- Hot reload atomic: yangi config validate bo'lmaguncha eski config'ga teginilmaydi (`DESIGN.md §4.7`)
- Fayl yo'li CLI flag'dan (`-config configs/example.yaml`) — shu birlamchi manba

---

## 2. Ko'rib chiqilgan variantlar

### 2.1 Format

**Format variantlari qisqacha ko'rib chiqildi:**

| Format | `+` | `−` | Qaror |
|---|---|---|---|
| **YAML** | inson uchun oson, comment, multi-line, Nginx/Traefik/Envoy — hammasi YAML yoki YAML-compatible | indentation-sensitive, spec kompleks | **Tanlanadi** |
| TOML | tartib aniq, valid-by-default | ierarxik nested konfiguratsiya uchun og'ir | Rad etiladi |
| JSON | universal, oson parse | comment yo'q, inson uchun yomon UX | Rad etiladi |
| HCL | Terraform bilan mos, expression'lar bor | kichik ekosistema, Go'da rare | Rad etiladi |

Format — **YAML**. Bu `CLAUDE.md` va `DESIGN.md §4.7`'ni tasdiqlaydi.

### 2.2 Loader

#### Variant A — `koanf` [tavsiya]

```go
import (
    "github.com/knadh/koanf/v2"
    "github.com/knadh/koanf/parsers/yaml"
    "github.com/knadh/koanf/providers/file"
    "github.com/knadh/koanf/providers/env"
)

k := koanf.New(".")
_ = k.Load(file.Provider("configs/example.yaml"), yaml.Parser())
_ = k.Load(env.Provider("SAMO_", ".", transform), nil)

var cfg ServerConfig
_ = k.Unmarshal("server", &cfg)

var mwCfg RateLimitConfig
_ = k.Unmarshal("middlewares.ratelimit", &mwCfg)
```

**+** Modular: provider (file, env, s3, confmap) + parser (yaml, json, toml) alohida paketlar — faqat kerakli qism binary'ga kiradi
**+** Kichik dependency tree — `gopkg.in/yaml.v3` + fsnotify, xolos
**+** Instance-based API (no global) — test izolyatsiyasi oson, bir necha instance bir vaqtda (eski/yangi config reload paytida)
**+** Sub-tree `Unmarshal` qulay — ADR-0001 middleware Factory uchun ideal
**+** File watcher provider'i bor (fsnotify wrapper)
**+** Pure Go, minimal reflection
**−** Ekosistema `viper`'dan kichikroq — ayrim edge case provider'lar (Consul/Vault bevosita) yo'q (bizga MVP'da kerak emas)
**−** Kamroq Stack Overflow savollar (lekin API sodda — xujjat yetarli)

#### Variant B — `viper`

```go
viper.SetConfigFile("configs/example.yaml")
viper.AutomaticEnv()
viper.SetEnvPrefix("SAMO")
_ = viper.ReadInConfig()

var cfg ServerConfig
_ = viper.UnmarshalKey("server", &cfg)
viper.WatchConfig()
```

**+** Eng mashhur Go config library — ecosystem keng, ko'p namuna
**+** Remote backend (Consul, etcd, Vault) — built-in
**+** `fsnotify` reload built-in
**+** Bir qator format'lar: yaml, toml, hcl, ini, env, properties
**−** **Global singleton** (`viper.SetConfigFile`, `viper.Get`) — default flow; `*viper.Viper` instance ham bor, lekin ko'p kod namunalari global'da
**−** **Katta dep tree:** hashicorp/hcl, magiconair/properties, subosito/gotenv, spf13/afero, crypt — keraksiz format'lar va remote backend'lar binary'ga tortiladi
**−** Sub-tree `UnmarshalKey` bor, lekin subtle bug'lar tarixi bor (case-insensitivity, map merging)
**−** API catch-all — `Get`, `GetString`, `GetStringSlice`, `UnmarshalKey`, `UnmarshalExact` — ko'p yo'l, kamroq konsistentlik
**−** Case-insensitive key'lar default — kutilmagan bug'lar manbai (masalan: backend URL path case'i)

#### Variant C — `gopkg.in/yaml.v3` (faqat standard-yaqin parser)

```go
data, _ := os.ReadFile(path)
var cfg Config
_ = yaml.Unmarshal(data, &cfg)
```

**+** Eng minimal — bitta dependency
**+** Struct tag'lar orqali to'liq nazorat
**+** Tushunish va debug qilish oson
**−** Env var overlay'ni qo'lda yozish kerak
**−** Multi-file merge'ni qo'lda yozish kerak
**−** File watcher'ni qo'lda yozish (fsnotify'ni yig'ish)
**−** Sub-tree Unmarshal — qaytadan marshal/unmarshal hile kerak ADR-0001 uchun
**−** Biz kodda `koanf`'ning 60%'ini qayta ixtiro qilamiz

#### Variant D — `envconfig` + `yaml.v3` (hybrid)

YAML fayl — static config; `kelseyhightower/envconfig` — env var'lar uchun alohida struct.

**+** Har manba aniq: YAML = deklarativ, env = secret
**+** Minimal dep'lar
**−** Ikki loader, ikki pipeline — validation va merge mantiqi ikki joyda
**−** Hot reload uchun fsnotify qo'lda
**−** Per-middleware config — yana qo'lda sub-tree

---

## 3. Qaror

**Format:** YAML
**Loader:** **`koanf`** (`github.com/knadh/koanf/v2`)

**Sabablar (muhimlilik tartibida):**

1. **Dependency minimalizm** — modular arxitektura: faqat `file`, `env`, `yaml` provider/parser yuklanadi. `viper`'ning katta dep tree'si kerak emas.
2. **Instance-based API** — global singleton yo'q. Hot reload'da **eski + yangi** `*koanf.Koanf` instance bir vaqtda yashaydi; yangi validate bo'lgach atomic swap (`DESIGN.md §4.7` diff-aware reload bilan mos).
3. **Sub-tree Unmarshal** — ADR-0001 middleware Factory (`cfg map[string]any` → struct) uchun ideal; `k.Unmarshal("middlewares.N.config", &target)`.
4. **Case-sensitive keys** — config'dagi backend URL va path'larda case-related bug xavfi yo'q.
5. **Pure Go, kichik surface** — supply-chain tahdid va binary hajmi kam.

### 3.1 Paket ro'yxati (`go.mod`'ga qo'shiladi)

```
github.com/knadh/koanf/v2
github.com/knadh/koanf/parsers/yaml
github.com/knadh/koanf/providers/file
github.com/knadh/koanf/providers/env
gopkg.in/yaml.v3                 // koanf yaml parser orqali
github.com/fsnotify/fsnotify     // file.Provider watcher orqali
```

### 3.2 Loader API skelet

```go
// internal/config/config.go
package config

type Config struct {
    Server      ServerConfig       `koanf:"server"`
    Balancer    string             `koanf:"balancer"`
    Backends    []BackendConfig    `koanf:"backends"`
    Health      HealthConfig       `koanf:"health"`
    Middlewares []MiddlewareConfig `koanf:"middlewares"`
    Telemetry   TelemetryConfig    `koanf:"telemetry"`
}

type MiddlewareConfig struct {
    Name   string         `koanf:"name"`
    Config map[string]any `koanf:"config"` // ADR-0001: Factory'ga uzatiladi
}

type Loader struct {
    path string
    k    *koanf.Koanf // current snapshot
}

func New(path string) *Loader { return &Loader{path: path} }

func (l *Loader) Load() (*Config, error) {
    k := koanf.New(".")
    if err := k.Load(file.Provider(l.path), yaml.Parser()); err != nil {
        return nil, fmt.Errorf("read %s: %w", l.path, err)
    }
    if err := k.Load(env.Provider("SAMO_", ".", envTransform), nil); err != nil {
        return nil, fmt.Errorf("env overlay: %w", err)
    }
    var cfg Config
    if err := k.Unmarshal("", &cfg); err != nil {
        return nil, fmt.Errorf("unmarshal: %w", err)
    }
    if err := cfg.Validate(); err != nil {
        return nil, fmt.Errorf("validate: %w", err)
    }
    l.k = k
    return &cfg, nil
}
```

### 3.3 Env var naming convention

Prefiks: `SAMO_`. Nested key'lar `__` bilan ajratiladi (dot `.` env'da ruxsat etilmaydi), pastki holatda. Misol:

| YAML path | Env var |
|---|---|
| `server.listen` | `SAMO_SERVER__LISTEN` |
| `server.tls.cert` | `SAMO_SERVER__TLS__CERT` |
| `telemetry.log.level` | `SAMO_TELEMETRY__LOG__LEVEL` |

`envTransform` funksiyasi `__` → `.` almashtiradi va key'ni pastki holatga keltiradi.

**Ogohlantirish:** env var'lar YAML array'larni override qilmaydi (list merge semantikasi murakkab). Array'lar faqat YAML fayl(lar)idan. Bu cheklov hujjatlashtiriladi.

### 3.4 Validation

MVP'da **ikki qatlam**:

1. **Struct tag'lar** — `go-playground/validator/v10` (ixtiyoriy, qo'shimcha dep):
   ```go
   type ServerConfig struct {
       Listen            string        `koanf:"listen" validate:"required,hostname_port"`
       ReadHeaderTimeout time.Duration `koanf:"read_header_timeout" validate:"gte=1s,lte=60s"`
   }
   ```
2. **Programmatic `Validate()`** — har struct uchun `Validate() error`, tag bilan ifodalanmaydigan qoidalar (masalan: `balancer` qiymati ro'yxatga olingan algoritmlardan birimi, `backends` bo'sh emasmi).

**Qaror:** MVP'da programmatic `Validate()`'ni ustun qo'yish. `validator/v10` qo'shilishi alohida kichik qaror — agar field'lar ko'payib ketsa qo'shiladi. Bu ADR qo'shimcha dep'ni **majburlamaydi**.

### 3.5 Hot reload (DESIGN.md §4.7 bilan mos)

```go
// internal/config/watcher.go
func (l *Loader) Watch(ctx context.Context, onChange func(*Config)) error {
    fp := file.Provider(l.path)
    return fp.Watch(func(event any, err error) {
        if err != nil { /* log */ return }
        newCfg, err := l.Load()
        if err != nil { /* log reload fail metric */ return }
        onChange(newCfg)
    })
}
```

SIGHUP handler `Loader.Load()`'ni chaqiradi va atomic pointer swap qiladi (server-level, bu ADR'dan tashqari).

**Diff-aware reload** (DESIGN.md §4.7):
- Faqat `backends`, `health`, `middlewares[].config` o'zgarsa — aktiv server ushlab turiladi, pool yangilanadi
- `server.listen`, `server.tls` o'zgarsa — reload rad etiladi, log'da warn ("restart required")
- Validation fail bo'lsa — eski config saqlanadi, `samo_config_reload_total{status="fail"}` oshadi

---

## 4. Oqibatlar

### Ijobiy

- Kichik dep tree — `viper`'ning ~20 dep'i o'rniga ~5
- Hot reload'da instance isolation — eski config ishlayotgan paytda yangisini qurish xavfsiz
- ADR-0001 middleware Factory bilan tabiiy integratsiya (sub-tree Unmarshal)
- Env var overlay — 12-factor yondashuv secret'lar uchun
- Test: har test o'z `koanf.Koanf`'ini yaratadi, global state yo'q

### Salbiy

- `koanf` `viper`'dan kam mashhur — Stack Overflow javoblari kamroq. **Mitigatsiya:** API sodda, rasmiy hujjat yetarli; namunalar `DESIGN.md §4.7`'da qoladi.
- Env var bilan array override qilinmaydi. **Mitigatsiya:** secret'lar odatda scalar (cert yo'llari, credentials) — bu cheklov prod'da muammo emas; hujjatlashtiriladi.
- Validation strategiyasi hali batafsil belgilanmagan (tag vs programmatic). **Mitigatsiya:** programmatic `Validate()`'dan boshlaymiz; tag'lar keyinroq qo'shiladi agar `Validate()` og'irlashsa.

### Neytral

- Remote config backend (Consul/Vault) — `CLAUDE.md` non-goal'ida; `koanf`'da keyinchalik provider qo'shish mumkin
- Config schema generation (JSON Schema, CUE) — hozir scope'dan tashqari; kelajakdagi ADR

---

## 5. Revisit sharti

Ushbu qaror quyidagi hollarda qayta ko'rib chiqiladi:

- Remote config backend (Consul/Vault/etcd) **real talab** bo'lib qolsa va `koanf` provider sifat/qo'llab-quvvatlash muammo bo'lsa
- Post-MVP'da admin API orqali dynamic config yozish kerak bo'lsa (CRUD) — loader rolining o'zi o'zgaradi
- Hot reload'da atomic swap'ni bajarish `koanf` API bilan og'ir bo'lib qolsa

**Faqat** "viper mashhurroq" — revisit uchun yetarli sabab emas.

---

## 6. Ochiq savollar

- **Validation library:** `go-playground/validator/v10` qo'shilsinmi yoki faqat programmatic `Validate()`? — MVP'da programmatic'dan boshlanadi; qayta ko'rib chiqish M3-M4 config kengayganda
- **Secret handling:** TLS key va boshqa sezgir qiymatlar faylda (restrictive permission) vs env var vs alohida secret provider? — hozir: fayl yoki env; Vault-style provider post-MVP
- **Schema versioning:** config fayl boshida `version: 1` maydoni kerakmi? — hozir kerak emas; birinchi breaking change'da qo'shiladi
- **`configs/example.yaml` vs `configs/schema.yaml`:** namuna va sxema alohida fayllarda saqlanishi — docs bosqichida hal qilinadi
- **CLI flag'lar loader'ga qanday ta'sir qiladi:** `-config` fayl yo'li, boshqa flag'lar (masalan: `-log-level`) loader ustidan override qilishi mumkinmi? — kichik CLI surface'ni MVP'da `-config` va `-version` bilan cheklaymiz, qolganlari YAML/env orqali

---

## 7. References

- `CLAUDE.md` — "Tanlovlar" bo'limi (koanf yoki viper)
- [`DESIGN.md §4.7`](../DESIGN.md) — Config manager, namunaviy YAML
- [`DESIGN.md §12`](../DESIGN.md) — Open questions (ADR-0003 placeholder)
- [`MVP-ROADMAP.md §3`](../MVP-ROADMAP.md) — Config loader, hot reload in-scope
- [`MVP-ROADMAP.md §5.7`](../MVP-ROADMAP.md) — Config hot reload acceptance
- [`ADR-0001 §3.5`](0001-plugin-middleware-architecture.md) — per-middleware config Unmarshal
- `koanf` — https://github.com/knadh/koanf
- `viper` — https://github.com/spf13/viper (rad etildi)
- `gopkg.in/yaml.v3` — https://pkg.go.dev/gopkg.in/yaml.v3
- `fsnotify` — https://github.com/fsnotify/fsnotify
- 12-Factor App (III. Config) — https://12factor.net/config
