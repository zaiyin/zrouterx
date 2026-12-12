### Provider China: pilihan endpoint International vs China + badge CN-only

- Provider berdomain China yang punya platform internasional (bigmodel,
  glm-cn, alibaba-cn, alicode, volcengine + coding/agent plan, minimax-cn,
  sensenova, agnes-cn, stepfun, codebuddy-cn) sekarang punya pilihan
  **Region** per koneksi di form tambah/edit koneksi, lengkap dengan host
  endpoint-nya (mis. `api.z.ai` vs `open.bigmodel.cn`,
  `dashscope-intl.aliyuncs.com` vs `dashscope.aliyuncs.com`,
  `ark.ap-southeast.bytepluses.com` vs `ark.cn-beijing.volces.com`,
  `api.stepfun.ai` vs `api.stepfun.com`). Koneksi baru default
  **International**; koneksi lama tanpa region tersimpan tetap di endpoint
  registry lama — tidak pindah diam-diam, karena key terikat region.
  Override baseUrl eksplisit tetap menang. Validasi key dan import model
  mengikuti region yang dipilih.
- Provider yang hanya punya endpoint China (radeon, hcnsec, internlm,
  modelscope, iflow, qoder-cn, yuanbao-web, baidu, tencent) ditandai badge
  **endpoint China** di kartu provider dan peringatan di halaman detail:
  dari luar China bisa lambat/tidak terjangkau, WARP/IP datacenter asing
  biasanya ditolak platform-nya — perlu proxy residensial China atau akun
  China. Contoh: InternLM (chat.intern-ai.org.cn) tetap tidak bisa lewat
  WARP; itu penolakan platform, bukan masalah gateway, dan tidak ada
  aggregator global di registry yang membawa model intern-*.
- Terverifikasi: tes unit resolusi region + konsistensi registry
  (default lama tidak berubah), build, vet-svelte, runtime VM.
  Reachability dari VM indikatif saja (egress proxy); verifikasi live
  menunggu router.
