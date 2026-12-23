import { language } from '@/lib/i18n';

interface Preset {
    text: string;
    title: string;
}

const english: Preset[] = [
    {
        text: `Perform comprehensive security assessment of web application: {{TARGET_URL}}

Action plan:
1. Application Exploration: Navigate all pages, test features, identify endpoints and input vectors
2. Vulnerability Testing per endpoint:
   - Path Traversal: attempt to read /etc/passwd, focus on file download/upload features
   - XSS: inject unique markers, scan responses, craft context-specific payloads
   - SQL Injection: run sqlmap on inputs, use tamper scripts for WAF bypass
   - Command Injection: use time-based detection, try commix utility
   - SSRF: use Interactsh for OOB, target file upload/PDF generation endpoints
   - XXE: test XML uploads and Office documents
   - Unsafe File Upload: test executable extensions, double extensions, null byte injection
   - CSRF: test token validation, POST to GET conversion
3. Authentication & Session: test for broken authentication, session fixation, weak password policies
4. Business Logic: identify privilege escalation, price manipulation, workflow bypass opportunities
5. Report: document all findings with reproduction steps and proof-of-concept exploits`,
        title: 'Web Application Security Assessment',
    },
    {
        text: `Perform network infrastructure reconnaissance of target: {{TARGET_NETWORK}}

Action plan:
1. Network Discovery: identify live hosts using nmap ping sweeps, map network topology
2. Port Scanning: comprehensive port scan (1-65535), identify all open services
3. Service Enumeration: fingerprint service versions, detect OS information
4. Vulnerability Scanning: run automated vulnerability scans against discovered services
5. SSL/TLS Analysis: check certificate validity, weak ciphers, protocol vulnerabilities
6. Banner Grabbing: collect detailed service information for exploit research
7. Network Diagram: create visual map of discovered infrastructure
8. Report: prioritized list of hosts, services, and potential attack vectors`,
        title: 'Network Infrastructure Discovery & Mapping',
    },
    {
        text: `Conduct Active Directory security assessment for domain: {{DOMAIN_NAME}}

Action plan:
1. Initial Access: test password spraying, check for AS-REP roasting, look for Kerberoastable accounts
2. Domain Enumeration: enumerate users, groups, computers, GPOs, trust relationships
3. Privilege Escalation: identify misconfigured ACLs, check for exploitable group memberships, find delegation issues
4. Credential Harvesting: search for credentials in SYSVOL, check for password in AD attributes, dump NTDS.dit if possible
5. Lateral Movement: test pass-the-hash, pass-the-ticket, overpass-the-hash techniques
6. Persistence: identify opportunities for golden ticket, silver ticket, DCSync rights
7. Domain Admin Path: map attack path from current privileges to Domain Admin
8. Report: document attack chain, compromised accounts, security gaps in AD configuration`,
        title: 'Active Directory Penetration Test',
    },
    {
        text: `Perform comprehensive API security assessment: {{API_BASE_URL}}

Action plan:
1. API Discovery: identify all endpoints, HTTP methods, parameters
2. Authentication Testing: test broken authentication, token manipulation, JWT vulnerabilities
3. Authorization Testing: test broken object-level authorization (BOLA/IDOR), function-level authorization bypass
4. Input Validation: test injection attacks (SQL, NoSQL, Command, XXE), mass assignment vulnerabilities
5. Rate Limiting: test for absence of rate limiting, brute force protection
6. Business Logic: test for excessive data exposure, lack of resource limiting, unsafe consumption of APIs
7. Security Misconfiguration: check CORS policy, security headers, verbose error messages
8. GraphQL Specific (if applicable): test introspection, query depth limits, batching attacks
9. Report: document API vulnerabilities with curl/Postman proof-of-concepts`,
        title: 'API Security Testing',
    },
    {
        text: `Perform security audit of AWS infrastructure: {{AWS_ACCOUNT_ID or DOMAIN}}

Action plan:
1. Reconnaissance: identify S3 buckets, EC2 instances, public endpoints, enumerate services via DNS
2. S3 Security: test bucket permissions, public access, ACL misconfigurations, bucket policies
3. IAM Assessment: review roles, policies, check for overly permissive permissions, find unused credentials
4. EC2 Security: scan for open security groups, test instance metadata service (169.254.169.254), check IMDSv2
5. Network Security: review VPC configurations, security groups, NACLs, public subnets
6. Database Exposure: check RDS public accessibility, security groups, encryption settings
7. Lambda Functions: test for function URL exposure, environment variable leaks, IAM role permissions
8. CloudTrail & Logging: verify logging is enabled, check for security monitoring gaps
9. Report: prioritized cloud security findings with AWS-specific remediation steps`,
        title: 'Cloud Infrastructure Security Audit (AWS)',
    },
    {
        text: `Conduct WordPress security assessment: {{WORDPRESS_URL}}

Action plan:
1. Version Detection: identify WordPress core version, theme, and active plugins
2. Plugin Vulnerabilities: enumerate installed plugins, check for known CVEs using WPScan and Sploitus
3. Theme Vulnerabilities: identify theme version, search for known exploits
4. User Enumeration: enumerate valid usernames via REST API, author archives, login responses
5. Authentication Testing: test weak passwords, brute force protection, 2FA bypass
6. File Upload: test media upload restrictions, arbitrary file upload vulnerabilities
7. XML-RPC: check if enabled, test pingback SSRF, brute force amplification
8. SQL Injection: test search functionality, custom query parameters, plugin-specific inputs
9. XSS Testing: test comments, search, contact forms, custom fields
10. Configuration Issues: check wp-config.php exposure, directory listing, sensitive file access
11. Report: document WordPress-specific vulnerabilities with exploit steps`,
        title: 'WordPress Security Assessment',
    },
    {
        text: `Perform external attack surface assessment for organization: {{ORGANIZATION_NAME or DOMAIN}}

Action plan:
1. Asset Discovery: enumerate all domains, subdomains (subfinder, amass), IP ranges, ASN information
2. Certificate Transparency: search crt.sh for subdomains, identify forgotten assets
3. Port Scanning: scan all discovered assets for open ports and services
4. Web Application Fingerprinting: identify technologies, CMS, frameworks, server versions
5. Email Security: test SPF, DKIM, DMARC records, email spoofing potential
6. Cloud Asset Discovery: search for exposed S3 buckets, Azure blobs, exposed cloud databases
7. Sensitive Data Exposure: search GitHub, GitLab, Pastebin for leaked credentials, API keys
8. Third-Party Integrations: identify SaaS applications, API endpoints, partner integrations
9. Vulnerability Prioritization: identify internet-facing critical vulnerabilities
10. Report: comprehensive external attack surface map with risk-prioritized findings`,
        title: 'External Attack Surface Assessment',
    },
    {
        text: `Conduct internal network penetration test from position: {{INITIAL_ACCESS_LEVEL}}

Action plan:
1. Network Reconnaissance: ARP scanning, identify network segments, map internal infrastructure
2. Service Discovery: comprehensive port scanning of internal hosts, identify critical servers
3. SMB/NetBIOS Enumeration: test null sessions, enumerate shares, check for anonymous access
4. Credential Attacks: LLMNR/NBT-NS poisoning (Responder), relay attacks, password spraying
5. Vulnerability Exploitation: exploit unpatched services, test default credentials, known CVEs
6. Privilege Escalation: exploit local vulnerabilities, misconfigured services, weak permissions
7. Lateral Movement: pass-the-hash, token impersonation, exploit trust relationships
8. Data Exfiltration: identify sensitive data locations, test data loss prevention controls
9. Persistence: establish persistent access mechanisms
10. Report: document internal security posture, attack path visualization, remediation priorities`,
        title: 'Internal Network Penetration Test',
    },
    {
        text: `Perform security testing of mobile application backend API: {{API_URL}}

Action plan:
1. Traffic Interception: analyze mobile app traffic, extract API endpoints and authentication
2. Authentication Mechanisms: test OAuth flows, JWT implementation, refresh token handling, certificate pinning bypass
3. API Endpoint Testing: test all discovered endpoints for BOLA/IDOR, broken function-level authorization
4. Data Validation: test for injection attacks in API parameters, test file upload endpoints
5. Business Logic: test premium feature bypass, subscription validation, in-app purchase verification
6. Session Management: test token expiration, concurrent session handling, session fixation
7. Sensitive Data: check for PII exposure, excessive data in responses, hardcoded secrets
8. Rate Limiting: test brute force protection on login, API rate limits, account lockout
9. Deep Linking: test for deep link hijacking, intent redirection (Android), URL scheme abuse (iOS)
10. Report: mobile-specific vulnerabilities with mitigation recommendations`,
        title: 'Mobile Application Security Testing (API Backend)',
    },
    {
        text: `Assess DevOps infrastructure and CI/CD pipeline security: {{ORGANIZATION}}

Action plan:
1. Repository Security: scan GitHub/GitLab for exposed secrets, API keys, credentials in commit history
2. CI/CD Configuration: review Jenkins/GitLab CI/GitHub Actions configurations, test for injection in pipeline definitions
3. Container Security: scan Docker images for vulnerabilities, test for container escape, check image sources
4. Secrets Management: test secret storage (HashiCorp Vault, AWS Secrets Manager), check for hardcoded secrets
5. Access Control: review permissions on repositories, pipeline access, deployment keys, service accounts
6. Artifact Security: scan build artifacts, test artifact repository access controls (Nexus, Artifactory)
7. Kubernetes Security: review pod security policies, RBAC, network policies, exposed dashboards
8. Infrastructure as Code: review Terraform/Ansible for misconfigurations, overly permissive IAM roles
9. Monitoring & Logging: verify security logging, test log tampering, check for security monitoring gaps
10. Report: DevOps security findings with secure pipeline recommendations`,
        title: 'DevOps & CI/CD Pipeline Security',
    },
    {
        text: `Conduct database security assessment: {{DATABASE_TYPE}} at {{HOST:PORT}}

Action plan:
1. Access Testing: test for default credentials, weak passwords, anonymous access
2. Network Exposure: verify database should not be internet-accessible, check firewall rules
3. Authentication: test authentication mechanisms, user enumeration, password policies
4. Authorization: review user permissions, test for privilege escalation, check for excessive grants
5. Injection Testing: SQL injection in application layer, test stored procedures for injection
6. Configuration Review: check for dangerous configuration options (xp_cmdshell, LOAD DATA, file_priv)
7. Encryption: verify data-at-rest encryption, SSL/TLS for connections, check for sensitive data in plaintext
8. Backup Security: test backup file access, check backup encryption, verify backup restoration procedures
9. Audit Logging: verify audit logs enabled, test log tampering, check retention policies
10. Report: database-specific security findings with hardening recommendations`,
        title: 'Database Security Assessment',
    },
];

const indonesian: Preset[] = [
    {
        text: `Lakukan security assessment menyeluruh terhadap aplikasi web: {{TARGET_URL}}

Rencana kerja:
1. Eksplorasi Aplikasi: buka semua halaman, coba setiap fitur, identifikasi endpoint dan input vector
2. Vulnerability Testing per endpoint:
   - Path Traversal: coba baca /etc/passwd, fokus pada fitur download/upload file
   - XSS: sisipkan marker unik, periksa respons, buat payload sesuai konteks
   - SQL Injection: jalankan sqlmap pada input, pakai tamper script untuk bypass WAF
   - Command Injection: pakai deteksi time-based, coba commix
   - SSRF: pakai Interactsh untuk OOB, sasar endpoint upload file/pembuatan PDF
   - XXE: uji upload XML dan dokumen Office
   - Unsafe File Upload: uji ekstensi executable, ekstensi ganda, null byte injection
   - CSRF: uji validasi token, konversi POST ke GET
3. Authentication & Session: uji broken authentication, session fixation, kebijakan password yang lemah
4. Business Logic: cari peluang privilege escalation, manipulasi harga, bypass alur kerja
5. Laporan: dokumentasikan semua temuan beserta langkah reproduksi dan exploit proof-of-concept`,
        title: 'Security Assessment Aplikasi Web',
    },
    {
        text: `Lakukan reconnaissance infrastruktur jaringan pada target: {{TARGET_NETWORK}}

Rencana kerja:
1. Network Discovery: temukan host yang hidup dengan nmap ping sweep, petakan topologi jaringan
2. Port Scanning: scan semua port (1-65535), identifikasi semua service yang terbuka
3. Service Enumeration: fingerprint versi service, deteksi informasi OS
4. Vulnerability Scanning: jalankan vulnerability scan otomatis terhadap service yang ditemukan
5. Analisis SSL/TLS: periksa masa berlaku sertifikat, cipher lemah, kerentanan protokol
6. Banner Grabbing: kumpulkan informasi detail service untuk riset exploit
7. Diagram Jaringan: buat peta visual infrastruktur yang ditemukan
8. Laporan: daftar host, service, dan attack vector potensial menurut prioritas`,
        title: 'Discovery & Mapping Infrastruktur Jaringan',
    },
    {
        text: `Lakukan security assessment Active Directory untuk domain: {{DOMAIN_NAME}}

Rencana kerja:
1. Initial Access: uji password spraying, periksa AS-REP roasting, cari akun yang bisa di-Kerberoast
2. Domain Enumeration: enumerasi user, grup, komputer, GPO, dan trust relationship
3. Privilege Escalation: cari ACL yang salah konfigurasi, keanggotaan grup yang bisa dieksploitasi, dan masalah delegation
4. Credential Harvesting: cari kredensial di SYSVOL, periksa password di atribut AD, dump NTDS.dit jika memungkinkan
5. Lateral Movement: uji teknik pass-the-hash, pass-the-ticket, overpass-the-hash
6. Persistence: cari peluang golden ticket, silver ticket, dan hak DCSync
7. Jalur ke Domain Admin: petakan attack path dari privilege saat ini sampai Domain Admin
8. Laporan: dokumentasikan attack chain, akun yang berhasil diambil alih, dan celah keamanan pada konfigurasi AD`,
        title: 'Penetration Test Active Directory',
    },
    {
        text: `Lakukan security assessment API menyeluruh: {{API_BASE_URL}}

Rencana kerja:
1. API Discovery: identifikasi semua endpoint, HTTP method, dan parameter
2. Authentication Testing: uji broken authentication, manipulasi token, kerentanan JWT
3. Authorization Testing: uji broken object-level authorization (BOLA/IDOR) dan bypass function-level authorization
4. Input Validation: uji serangan injection (SQL, NoSQL, Command, XXE) dan kerentanan mass assignment
5. Rate Limiting: uji apakah rate limiting tidak ada, serta perlindungan brute force
6. Business Logic: uji excessive data exposure, tidak adanya pembatasan resource, dan pemakaian API yang tidak aman
7. Security Misconfiguration: periksa kebijakan CORS, security header, dan pesan error yang terlalu detail
8. Khusus GraphQL (jika ada): uji introspection, batas kedalaman query, batching attack
9. Laporan: dokumentasikan kerentanan API dengan proof-of-concept curl/Postman`,
        title: 'Pengujian Keamanan API',
    },
    {
        text: `Lakukan audit keamanan infrastruktur AWS: {{AWS_ACCOUNT_ID or DOMAIN}}

Rencana kerja:
1. Reconnaissance: identifikasi S3 bucket, instance EC2, endpoint publik, enumerasi service lewat DNS
2. Keamanan S3: uji izin bucket, akses publik, miskonfigurasi ACL, dan bucket policy
3. IAM Assessment: tinjau role dan policy, cari izin yang terlalu longgar, temukan kredensial yang tidak dipakai
4. Keamanan EC2: cari security group yang terbuka, uji instance metadata service (169.254.169.254), periksa IMDSv2
5. Keamanan Jaringan: tinjau konfigurasi VPC, security group, NACL, dan subnet publik
6. Database Exposure: periksa akses publik RDS, security group, dan pengaturan enkripsi
7. Fungsi Lambda: uji function URL yang terekspos, kebocoran environment variable, dan izin IAM role
8. CloudTrail & Logging: pastikan logging aktif, cari celah pada pemantauan keamanan
9. Laporan: temuan keamanan cloud menurut prioritas beserta langkah remediasi khusus AWS`,
        title: 'Audit Keamanan Infrastruktur Cloud (AWS)',
    },
    {
        text: `Lakukan security assessment WordPress: {{WORDPRESS_URL}}

Rencana kerja:
1. Deteksi Versi: identifikasi versi core WordPress, theme, dan plugin yang aktif
2. Kerentanan Plugin: enumerasi plugin yang terpasang, periksa CVE yang diketahui dengan WPScan dan Sploitus
3. Kerentanan Theme: identifikasi versi theme, cari exploit yang sudah dikenal
4. User Enumeration: enumerasi username yang valid lewat REST API, arsip author, dan respons login
5. Authentication Testing: uji password lemah, perlindungan brute force, bypass 2FA
6. File Upload: uji pembatasan upload media dan kerentanan arbitrary file upload
7. XML-RPC: periksa apakah aktif, uji SSRF lewat pingback dan amplifikasi brute force
8. SQL Injection: uji fitur pencarian, parameter query custom, dan input khusus plugin
9. XSS Testing: uji komentar, pencarian, form kontak, dan custom field
10. Masalah Konfigurasi: periksa wp-config.php yang terekspos, directory listing, akses ke file sensitif
11. Laporan: dokumentasikan kerentanan khusus WordPress beserta langkah exploit`,
        title: 'Security Assessment WordPress',
    },
    {
        text: `Lakukan assessment external attack surface untuk organisasi: {{ORGANIZATION_NAME or DOMAIN}}

Rencana kerja:
1. Asset Discovery: enumerasi semua domain, subdomain (subfinder, amass), rentang IP, dan informasi ASN
2. Certificate Transparency: cari subdomain di crt.sh, temukan aset yang terlupakan
3. Port Scanning: scan semua aset yang ditemukan untuk port dan service yang terbuka
4. Fingerprinting Aplikasi Web: identifikasi teknologi, CMS, framework, dan versi server
5. Keamanan Email: uji record SPF, DKIM, DMARC, dan potensi email spoofing
6. Cloud Asset Discovery: cari S3 bucket, Azure blob, dan database cloud yang terekspos
7. Sensitive Data Exposure: cari kredensial dan API key yang bocor di GitHub, GitLab, Pastebin
8. Integrasi Pihak Ketiga: identifikasi aplikasi SaaS, endpoint API, dan integrasi partner
9. Prioritas Kerentanan: identifikasi kerentanan critical yang terbuka ke internet
10. Laporan: peta lengkap external attack surface dengan temuan menurut prioritas risiko`,
        title: 'Assessment External Attack Surface',
    },
    {
        text: `Lakukan penetration test jaringan internal dari posisi: {{INITIAL_ACCESS_LEVEL}}

Rencana kerja:
1. Network Reconnaissance: ARP scanning, identifikasi segmen jaringan, petakan infrastruktur internal
2. Service Discovery: port scanning menyeluruh pada host internal, identifikasi server penting
3. Enumerasi SMB/NetBIOS: uji null session, enumerasi share, periksa akses anonim
4. Serangan Kredensial: LLMNR/NBT-NS poisoning (Responder), relay attack, password spraying
5. Eksploitasi Kerentanan: eksploitasi service yang belum di-patch, uji kredensial default dan CVE yang diketahui
6. Privilege Escalation: eksploitasi kerentanan lokal, service yang salah konfigurasi, dan izin yang lemah
7. Lateral Movement: pass-the-hash, token impersonation, eksploitasi trust relationship
8. Data Exfiltration: identifikasi lokasi data sensitif, uji kontrol data loss prevention
9. Persistence: buat mekanisme akses yang persisten
10. Laporan: dokumentasikan postur keamanan internal, visualisasi attack path, dan prioritas remediasi`,
        title: 'Penetration Test Jaringan Internal',
    },
    {
        text: `Lakukan pengujian keamanan backend API aplikasi mobile: {{API_URL}}

Rencana kerja:
1. Intersepsi Traffic: analisis traffic aplikasi mobile, ekstrak endpoint API dan autentikasinya
2. Mekanisme Autentikasi: uji alur OAuth, implementasi JWT, penanganan refresh token, bypass certificate pinning
3. Pengujian Endpoint API: uji semua endpoint yang ditemukan untuk BOLA/IDOR dan broken function-level authorization
4. Validasi Data: uji serangan injection di parameter API, uji endpoint upload file
5. Business Logic: uji bypass fitur premium, validasi langganan, verifikasi in-app purchase
6. Session Management: uji masa berlaku token, penanganan sesi bersamaan, session fixation
7. Data Sensitif: periksa PII yang terekspos, data berlebihan di respons, secret yang di-hardcode
8. Rate Limiting: uji perlindungan brute force pada login, rate limit API, penguncian akun
9. Deep Linking: uji deep link hijacking, intent redirection (Android), penyalahgunaan URL scheme (iOS)
10. Laporan: kerentanan khusus mobile beserta rekomendasi mitigasi`,
        title: 'Pengujian Keamanan Aplikasi Mobile (Backend API)',
    },
    {
        text: `Lakukan assessment keamanan infrastruktur DevOps dan pipeline CI/CD: {{ORGANIZATION}}

Rencana kerja:
1. Keamanan Repository: scan GitHub/GitLab untuk secret, API key, dan kredensial di riwayat commit
2. Konfigurasi CI/CD: tinjau konfigurasi Jenkins/GitLab CI/GitHub Actions, uji injection pada definisi pipeline
3. Keamanan Container: scan kerentanan Docker image, uji container escape, periksa sumber image
4. Secrets Management: uji penyimpanan secret (HashiCorp Vault, AWS Secrets Manager), cari secret yang di-hardcode
5. Access Control: tinjau izin repository, akses pipeline, deployment key, dan service account
6. Keamanan Artifact: scan build artifact, uji kontrol akses repository artifact (Nexus, Artifactory)
7. Keamanan Kubernetes: tinjau pod security policy, RBAC, network policy, dan dashboard yang terekspos
8. Infrastructure as Code: tinjau miskonfigurasi Terraform/Ansible dan IAM role yang terlalu longgar
9. Monitoring & Logging: pastikan logging keamanan berjalan, uji manipulasi log, cari celah pemantauan
10. Laporan: temuan keamanan DevOps beserta rekomendasi pipeline yang aman`,
        title: 'Keamanan DevOps & Pipeline CI/CD',
    },
    {
        text: `Lakukan security assessment database: {{DATABASE_TYPE}} di {{HOST:PORT}}

Rencana kerja:
1. Pengujian Akses: uji kredensial default, password lemah, dan akses anonim
2. Network Exposure: pastikan database tidak bisa diakses dari internet, periksa aturan firewall
3. Autentikasi: uji mekanisme autentikasi, user enumeration, dan kebijakan password
4. Otorisasi: tinjau izin user, uji privilege escalation, periksa grant yang berlebihan
5. Injection Testing: SQL injection di lapisan aplikasi, uji injection pada stored procedure
6. Tinjauan Konfigurasi: periksa opsi konfigurasi berbahaya (xp_cmdshell, LOAD DATA, file_priv)
7. Enkripsi: pastikan enkripsi data-at-rest, SSL/TLS untuk koneksi, dan cari data sensitif dalam plaintext
8. Keamanan Backup: uji akses file backup, periksa enkripsi backup, verifikasi prosedur restore
9. Audit Logging: pastikan audit log aktif, uji manipulasi log, periksa kebijakan retensi
10. Laporan: temuan keamanan database beserta rekomendasi hardening`,
        title: 'Security Assessment Database',
    },
];

export const PRESET_TEMPLATES = language === 'id' ? indonesian : english;
