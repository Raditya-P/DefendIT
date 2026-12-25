<div align="center">

<img src="frontend/public/favicon/favicon.svg" alt="Logo DefendIT" width="160" height="160">

# DefendIT (DIT)

**Menjaga Keamanan Menggunakan AI**

<p>
<a href="README.md"><img src="https://img.shields.io/badge/Bahasa_Indonesia-ce1126?style=for-the-badge" alt="Bahasa Indonesia (halaman ini)"></a>
<a href="README.en.md"><img src="https://img.shields.io/badge/English-6b7280?style=for-the-badge" alt="Read in English"></a>
</p>

<p>
<a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="Lisensi MIT"></a>
<img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white" alt="Go 1.26">
<img src="https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black" alt="React 19">
<img src="https://img.shields.io/badge/Docker_Compose-2496ED?logo=docker&logoColor=white" alt="Docker Compose">
<img src="https://img.shields.io/badge/Self--hosted-333333" alt="Self-hosted">
</p>

[Fitur](#fitur) · [Tampilan](#tampilan) · [Cara Kerja](#cara-kerja) · [Mulai Cepat](#mulai-cepat) · [Dokumentasi](#dokumentasi)

</div>

DefendIT adalah platform open-source dan self-hosted untuk penetration testing dengan bantuan AI. Anda cukup menjelaskan target dan tujuannya dengan bahasa biasa, lalu sekumpulan agent AI menyusun rencana, menjalankan tool keamanan di dalam sandbox Docker, mengingat apa yang sudah ditemukan, dan menuangkan hasilnya menjadi laporan. Semuanya berjalan di server Anda sendiri dengan model pilihan Anda.

> [!WARNING]
> **Hanya untuk pengujian yang berizin.** Gunakan DefendIT hanya pada sistem milik Anda atau sistem yang pemiliknya sudah memberi izin tertulis. Menguji sistem tanpa izin melanggar hukum. Baca [EULA](EULA.md) sebelum memakai.

<div align="center">
<img src="docs/images/dashboard-id.png" alt="Dashboard DefendIT dalam Bahasa Indonesia" width="90%">
</div>

## Fitur

| | Fitur | Yang Anda dapatkan |
|---|---|---|
| 🤖 | **Tim agent** | Planner membagi pekerjaan menjadi subtask dan memberikannya ke [agent profile](backend/docs/agent_profiles.md) yang paling cocok, dari spesialis web dan cloud sampai penguji aplikasi berbasis model AI. Pekerjaan yang tidak saling bergantung bisa dikerjakan beberapa [sub-agent](backend/docs/subagents.md) sekaligus. |
| 🧪 | **Sandbox Docker** | Command dijalankan di container terpisah untuk tiap flow, dengan tool seperti nmap, Metasploit, dan sqlmap. |
| ✅ | **Hasil diperiksa** | Agent verifier [mencocokkan hasil](backend/docs/result_checks.md) dengan apa yang benar-benar dijalankan, lalu mengonfirmasi temuan atau menandainya sebagai false positive. Empat kelemahan web yang umum juga bisa diuji ulang dengan aturan tetap, tanpa AI. |
| 🚨 | **Sudah dieksploitasi** | Temuan yang CVE-nya ada di [katalog CISA](backend/docs/known_exploited.md), yaitu daftar kerentanan yang sudah dipakai penyerang, diberi tanda. Katalognya diperbarui setiap hari. |
| 🎯 | **Nilai tetap akurat** | Alamat, hash, atau token yang [salah salin](backend/docs/integrity_and_recall.md) terdeteksi sebelum dipakai, dan semua command lama beserta output-nya bisa dicari kembali. |
| 🗺️ | **Attack chain** | [Grafik langsung](backend/docs/attack_chain.md) dari port terbuka pertama sampai akses yang didapat, lengkap dengan tabel dan timeline. |
| 📄 | **Temuan dan laporan** | Temuan diberi nilai CVSS 3.1 dan severity, lalu dijadikan [laporan](backend/docs/reports.md) klien, teknis, atau eksekutif dalam PDF, Word, dan Markdown dengan logo Anda, memakai report template bawaan atau buatan sendiri. Template bawaan juga mencantumkan apa yang belum diuji. |
| 🔁 | **Membandingkan flow** | [Bandingkan flow](backend/docs/flow_comparison.md) dengan flow sebelumnya untuk melihat temuan, host, dan layanan yang baru, berubah, atau kali ini tidak ditemukan. |
| 🌐 | **Live browser** | Sesi Chrome per flow yang dipakai agent. Anda bisa [menonton dan ikut mengendalikan](backend/docs/live_browser.md), misalnya untuk login. |
| 💻 | **Terminal sendiri** | [Buka terminal Anda](backend/docs/terminals_and_saved_files.md) di sandbox flow. File yang dibuat di `/work` tetap tersimpan. |
| 🔌 | **MCP dan plugin** | Hubungkan [MCP server dan plugin](backend/docs/mcp_and_plugins.md) Anda. Hanya fungsi yang Anda centang yang bisa dipanggil agent. |
| 🧩 | **MCP server bawaan** | MITRE ATT&CK, Shodan, VirusTotal, dan GitHub (read-only) di satu [MCP gateway](backend/docs/mcp_and_plugins.md#bundled-servers) opsional. |
| 🧠 | **Memori** | Hasil riset dan cara yang berhasil disimpan di PostgreSQL dengan pgvector. Knowledge graph berbasis Neo4j bersifat opsional. |
| 🇮🇩 | **Dua bahasa** | Antarmuka Bahasa Indonesia (default) dan English. Judul dan teks tetap pada laporan mengikuti bahasa laporan. |
| ⚙️ | **Kendali dan otomasi** | [Batas waktu, ukuran rencana, dan jumlah sub-agent](backend/docs/config.md#run-settings) diatur per flow. REST dan GraphQL API dengan API token. |

<details>
<summary><b>Provider LLM dan mesin pencari yang didukung</b></summary>

- **LLM:** OpenAI, Anthropic, Google Gemini, AWS Bedrock, Ollama, DeepSeek, GLM, Kimi, Qwen, MiniMax, Mistral, xAI, serta endpoint lain yang kompatibel dengan OpenAI (termasuk vLLM dan Azure OpenAI).
- **Pencarian:** DuckDuckGo, Google, Tavily, Firecrawl, Traversaal, Perplexity, SearXNG, Sploitus, dan mesin internal berbasis browser.

</details>

## Tampilan

<table>
<tr>
<td width="50%" align="center"><img src="docs/images/dashboard-id.png" alt="Halaman dashboard"><br><sub><b>Dashboard</b>: ringkasan aktivitas</sub></td>
<td width="50%" align="center"><img src="docs/images/flow-id.png" alt="Halaman flow"><br><sub><b>Flow</b>: pantau agent bekerja</sub></td>
</tr>
<tr>
<td width="50%" align="center"><img src="docs/images/attack-chain-id.png" alt="Grafik attack chain"><br><sub><b>Attack chain</b>: jalur dari recon sampai akses</sub></td>
<td width="50%" align="center"><img src="docs/images/findings-id.png" alt="Daftar temuan"><br><sub><b>Temuan</b>: severity dan status tiap temuan</sub></td>
</tr>
<tr>
<td width="50%" align="center"><img src="docs/images/mcp-id.png" alt="Pengaturan MCP server"><br><sub><b>MCP server</b>: pilih fungsi untuk agent</sub></td>
<td width="50%" align="center"><img src="docs/images/login-id.png" alt="Halaman login"><br><sub><b>Login</b></sub></td>
</tr>
</table>

## Cara Kerja

```mermaid
flowchart LR
    U([Anda]) --> W[Web UI dan API]
    W --> P[Agent perencana]
    P --> S[Agent spesialis]
    S --> D[Sandbox Docker]
    S --> M[(PostgreSQL dan pgvector)]
    S --> R[Temuan dan laporan]
```

1. **Jelaskan target.** Buat flow, pilih provider, lalu tulis target, ruang lingkup, dan hasil yang diharapkan.
2. **Agent menyusun rencana.** Tugas dipecah menjadi subtask, dan rencana disesuaikan setelah setiap subtask selesai.
3. **Eksekusi di sandbox.** Agent spesialis menjalankan tool, browser, dan pencarian. Anda bisa memantau dan ikut mengarahkan.
4. **Periksa dan laporkan.** Hasil diverifikasi, dicatat sebagai temuan, lalu dijadikan laporan.

## Mulai Cepat

**Kebutuhan:** Docker dengan Docker Compose (atau [Podman](docs/guide.md#running-defendit-with-podman)), minimal 2 vCPU, RAM 4 GB, ruang disk kosong 20 GB, koneksi internet, dan API key dari minimal satu provider LLM (atau model lokal lewat Ollama/vLLM).

> [!NOTE]
> Docker image sudah dipublikasikan untuk amd64 dan arm64, jadi cukup diunduh. Binary installer belum dipublikasikan, jadi di-build dari repository ini.

### Pilihan 1: Installer interaktif (disarankan)

Perlu Go dengan versi sesuai [`backend/go.mod`](backend/go.mod).

```bash
git clone https://github.com/Raditya-P/DefendIT.git defendit-src && cd defendit-src

# Unduh image
docker pull ghcr.io/raditya-p/defendit:latest

# Build installer ke direktori instalasi terpisah
mkdir -p ../defendit
(cd backend && go generate ./cmd/installer/... && go build -o ../../defendit/installer ./cmd/installer)

cd ../defendit && ./installer
```

Installer memeriksa sistem, menyiapkan `.env`, provider, dan mesin pencari, lalu menjalankan stack. Installer memerlukan akses ke Docker: jalankan dengan `sudo`, atau sebagai user anggota grup `docker` (setara akses root).

### Pilihan 2: Docker Compose manual

```bash
git clone https://github.com/Raditya-P/DefendIT.git && cd DefendIT

cp .env.example .env
cp examples/configs/custom-openai.provider.yml example.custom.provider.yml
cp examples/configs/ollama-llama318b.provider.yml example.ollama.provider.yml
cp examples/configs/bedrock.provider.yml example.bedrock.provider.yml
```

Buka `.env`, isi minimal satu provider (misalnya `OPEN_AI_KEY` atau `ANTHROPIC_API_KEY`), lalu ganti `COOKIE_SIGNING_SALT` dan password database dengan nilai Anda sendiri. Setelah itu:

```bash
docker compose up -d
```

### Login pertama

Buka **https://localhost:8443**. Browser akan memperingatkan soal sertifikat self-signed.

| Email | Password |
|---|---|
| `admin@defendit.local` | `admin` |

> [!IMPORTANT]
> Segera ganti password default sebelum dipakai untuk pekerjaan sungguhan. Secara default layanan hanya bisa diakses dari `localhost`. Untuk membukanya ke jaringan, ikuti [panduan akses eksternal](docs/guide.md#accessing-defendit-from-external-networks).

## Stack Opsional

Jalankan bersama stack utama, contohnya `docker compose -f docker-compose.yml -f docker-compose-mcp.yml up -d`.

| Stack | Untuk apa | Compose file | Panduan |
|---|---|---|---|
| Graphiti (beta) | Knowledge graph berbasis Neo4j | `docker-compose-graphiti.yml` | [Graphiti](docs/guide.md#knowledge-graph-integration-graphiti) |
| Langfuse | Analitik dan trace LLM | `docker-compose-langfuse.yml` | [Langfuse](docs/guide.md#langfuse-integration) |
| Observability | Metrik, log, dan trace dengan Grafana | `docker-compose-observability.yml` | [Monitoring](docs/guide.md#monitoring-and-observability) |
| MCP gateway | MITRE ATT&CK, Shodan, VirusTotal, GitHub | `docker-compose-mcp.yml` | [MCP server bawaan](backend/docs/mcp_and_plugins.md#bundled-servers) |

Setiap stack memerlukan pengaturan di `.env`, jadi baca panduannya lebih dulu.

## Dokumentasi

Dokumentasi teknis ditulis dalam English.

- [**DefendIT Guide**](docs/guide.md): manual lengkap, mulai dari instalasi, konfigurasi provider, API, sampai testing.

<details>
<summary><b>Dokumen per topik</b></summary>

| Topik | Dokumen |
|---|---|
| Konfigurasi | [config.md](backend/docs/config.md), [docker.md](backend/docs/docker.md), [installer.md](backend/docs/installer.md) |
| Cara kerja flow | [flow_execution.md](backend/docs/flow_execution.md), [controller.md](backend/docs/controller.md), [subagents.md](backend/docs/subagents.md), [agent_profiles.md](backend/docs/agent_profiles.md), [result_checks.md](backend/docs/result_checks.md) |
| Fitur | [reports.md](backend/docs/reports.md), [flow_comparison.md](backend/docs/flow_comparison.md), [known_exploited.md](backend/docs/known_exploited.md), [attack_chain.md](backend/docs/attack_chain.md), [live_browser.md](backend/docs/live_browser.md), [terminals_and_saved_files.md](backend/docs/terminals_and_saved_files.md), [mcp_and_plugins.md](backend/docs/mcp_and_plugins.md) |
| Konteks dan memori | [chain_ast.md](backend/docs/chain_ast.md), [chain_summary.md](backend/docs/chain_summary.md), [integrity_and_recall.md](backend/docs/integrity_and_recall.md), [database.md](backend/docs/database.md) |
| Model dan prompt | [ollama.md](backend/docs/ollama.md), [gemini.md](backend/docs/gemini.md), [llms_how_to.md](backend/docs/llms_how_to.md), [prompt_engineering_defendit.md](backend/docs/prompt_engineering_defendit.md) |
| Operasional | [observability.md](backend/docs/observability.md), [langfuse.md](backend/docs/langfuse.md), [analytics_api.md](backend/docs/analytics_api.md), [dependency_advisories.md](backend/docs/dependency_advisories.md), [false_alarm_test.md](backend/docs/false_alarm_test.md) |

</details>

## Pengembangan

```bash
# Backend (dari backend/)
go mod download && go generate ./cmd/installer/files/
go test ./...

# Frontend (dari frontend/)
nvm use && corepack enable && pnpm install
pnpm run dev          # http://localhost:8000
pnpm run test
```

## Kontribusi

Laporan bug, pertanyaan, dan pull request diterima lewat [GitHub Issues](https://github.com/Raditya-P/DefendIT/issues). Sebelum menambah dependency, baca [panduan kepatuhan lisensi](CONTRIBUTING.md).

## Lisensi dan Kredit

DefendIT dibuat oleh [Raditya Pratama](https://github.com/Raditya-P) dan berlisensi [MIT](LICENSE).

Terima kasih juga kepada [Emerging Architectures for LLM Applications](https://lilianweng.github.io/posts/2023-06-23-agent), [A Survey of Autonomous LLM Agents](https://arxiv.org/abs/2403.08299), dan [Codel](https://github.com/semanser/codel) karya Andriy Semenets sebagai inspirasi arsitektur awal. Laporan lisensi dependency ada di [licenses/](licenses/).

Data MITRE ATT&CK pada MCP gateway: © The MITRE Corporation. This work is reproduced and distributed with the permission of The MITRE Corporation.
