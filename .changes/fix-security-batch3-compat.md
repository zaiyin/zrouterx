### Security batch compatibility

- A weak persisted `jwt-secret` copied with an existing data directory is now replaced with a strong generated secret. Existing session cookies are invalidated, but the dashboard password stored in SQLite is unchanged so the operator can log in again with the same password. A strong persisted secret is preserved byte-for-byte.
- The dashboard CSRF Origin check also covers admin state-changing routes (shutdown, self-update, health reset). Same-origin access through a LAN IP and port such as `http://10.0.0.1:20128` remains valid because the Origin host, including its port, is compared with the request Host.
