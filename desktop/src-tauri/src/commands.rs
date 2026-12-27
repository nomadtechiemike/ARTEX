//! Thin-client helper commands, intentionally dependency-light (std + serde
//! only) so the desktop shell stays small and easy to audit. Nothing here
//! touches the ARTEX API itself — the panel does that once the webview is
//! pointed at it.

use std::fs;
use std::net::{TcpStream, ToSocketAddrs};
use std::path::PathBuf;
use std::process::Command;
use std::time::Duration;

use serde::{Deserialize, Serialize};
use tauri::{AppHandle, Manager};

/// Result of probing for a local Docker engine. The desktop shell reports this
/// to the user; it never installs Docker (per the build plan: detect, don't
/// auto-install).
#[derive(Serialize)]
pub struct DockerStatus {
    /// The `docker` CLI is on PATH.
    pub installed: bool,
    /// The daemon answered (an engine is actually running).
    pub running: bool,
    /// Server version string when running.
    pub version: Option<String>,
    /// Human-readable detail for the UI.
    pub detail: String,
}

/// Detect a local Docker engine by asking the CLI for the server version. A
/// missing binary means not installed; a binary that errors (daemon down,
/// permission denied) means installed-but-not-running.
#[tauri::command]
pub fn detect_docker() -> DockerStatus {
    match Command::new("docker")
        .args(["version", "--format", "{{.Server.Version}}"])
        .output()
    {
        Err(_) => DockerStatus {
            installed: false,
            running: false,
            version: None,
            detail: "Docker CLI not found on PATH.".into(),
        },
        Ok(out) => {
            let version = String::from_utf8_lossy(&out.stdout).trim().to_string();
            if out.status.success() && !version.is_empty() {
                DockerStatus {
                    installed: true,
                    running: true,
                    version: Some(version.clone()),
                    detail: format!("Docker engine {version} is running."),
                }
            } else {
                let stderr = String::from_utf8_lossy(&out.stderr).trim().to_string();
                DockerStatus {
                    installed: true,
                    running: false,
                    version: None,
                    detail: if stderr.is_empty() {
                        "Docker is installed but the engine is not responding.".into()
                    } else {
                        stderr
                    },
                }
            }
        }
    }
}

/// Reachability of an ARTEX server, as reported to the launcher.
#[derive(Serialize)]
pub struct ServerProbe {
    pub reachable: bool,
    pub detail: String,
}

/// Probe whether something is listening at the URL's host:port. This is a plain
/// TCP connect with a short timeout — enough to tell the user "the server is up"
/// before we navigate the webview to it. It deliberately does not speak HTTP or
/// authenticate; the panel does that.
#[tauri::command]
pub fn probe_server(url: String) -> ServerProbe {
    let (host, port) = match parse_host_port(&url) {
        Some(hp) => hp,
        None => {
            return ServerProbe {
                reachable: false,
                detail: format!("Could not parse a host and port from {url:?}."),
            }
        }
    };
    let addr_iter = match (host.as_str(), port).to_socket_addrs() {
        Ok(it) => it,
        Err(e) => {
            return ServerProbe {
                reachable: false,
                detail: format!("Could not resolve {host}:{port}: {e}"),
            }
        }
    };
    for addr in addr_iter {
        if TcpStream::connect_timeout(&addr, Duration::from_millis(1500)).is_ok() {
            return ServerProbe {
                reachable: true,
                detail: format!("Reached {host}:{port}."),
            };
        }
    }
    ServerProbe {
        reachable: false,
        detail: format!("Nothing is listening at {host}:{port}."),
    }
}

/// Minimal URL → (host, port) parser, scheme-aware, no external crate. Handles
/// http/https with optional explicit port and an optional path; returns None if
/// no host can be found. IPv6 literals are not handled (B1 targets host names
/// and IPv4).
fn parse_host_port(url: &str) -> Option<(String, u16)> {
    let trimmed = url.trim();
    let (scheme_port, rest) = if let Some(r) = trimmed.strip_prefix("http://") {
        (80u16, r)
    } else if let Some(r) = trimmed.strip_prefix("https://") {
        (443u16, r)
    } else {
        (80u16, trimmed)
    };
    // Authority is everything before the first '/', '?' or '#'.
    let authority = rest
        .split(['/', '?', '#'])
        .next()
        .unwrap_or("")
        .trim_end_matches('.');
    if authority.is_empty() {
        return None;
    }
    // Strip any user-info (user@host) — not expected, but be safe.
    let hostport = authority.rsplit('@').next().unwrap_or(authority);
    match hostport.rsplit_once(':') {
        Some((h, p)) if !h.is_empty() => {
            let port = p.parse::<u16>().ok()?;
            Some((h.to_string(), port))
        }
        _ => Some((hostport.to_string(), scheme_port)),
    }
}

/// Persisted launcher state. Kept intentionally small for B1: the last server
/// used and the set of known servers. Secrets are NOT stored here — OS-keychain
/// credential storage is a later phase.
#[derive(Serialize, Deserialize, Default)]
pub struct AppConfig {
    #[serde(default)]
    pub last_url: String,
    #[serde(default)]
    pub servers: Vec<String>,
}

fn config_path(app: &AppHandle) -> Result<PathBuf, String> {
    let dir = app
        .path()
        .app_config_dir()
        .map_err(|e| format!("no config directory: {e}"))?;
    Ok(dir.join("config.json"))
}

/// Load the launcher config, returning defaults when none exists yet.
#[tauri::command]
pub fn load_config(app: AppHandle) -> AppConfig {
    let path = match config_path(&app) {
        Ok(p) => p,
        Err(_) => return AppConfig::default(),
    };
    match fs::read(&path) {
        Ok(bytes) => serde_json::from_slice(&bytes).unwrap_or_default(),
        Err(_) => AppConfig::default(),
    }
}

/// Persist the launcher config, creating the config directory on first write.
#[tauri::command]
pub fn save_config(app: AppHandle, config: AppConfig) -> Result<(), String> {
    let path = config_path(&app)?;
    if let Some(parent) = path.parent() {
        fs::create_dir_all(parent).map_err(|e| format!("create config dir: {e}"))?;
    }
    let bytes = serde_json::to_vec_pretty(&config).map_err(|e| format!("serialize config: {e}"))?;
    fs::write(&path, bytes).map_err(|e| format!("write config: {e}"))
}

// --- Live activity monitor -------------------------------------------------
// Unlike the helpers above, these DO call the ARTEX API — on purpose, from
// Rust, so the webview is not blocked by cross-origin (CORS) rules it would hit
// if it fetched the API directly. All three are read-only except `artex_login`,
// which trades a username/password for a short-lived session token that the
// webview holds in memory only (it is never written to disk).

fn api_base(url: &str) -> String {
    url.trim().trim_end_matches('/').to_string()
}

/// Exchange panel credentials for a session token. The token is returned to the
/// webview and never persisted here.
#[tauri::command]
pub fn artex_login(url: String, username: String, password: String) -> Result<String, String> {
    let endpoint = format!("{}/api/auth/login", api_base(&url));
    let resp = ureq::post(&endpoint)
        .timeout(Duration::from_secs(10))
        .send_json(serde_json::json!({ "username": username, "password": password }))
        .map_err(|e| format!("login request failed: {e}"))?;
    let v: serde_json::Value = resp
        .into_json()
        .map_err(|e| format!("could not read login response: {e}"))?;
    v.get("token")
        .and_then(|t| t.as_str())
        .map(|s| s.to_string())
        .ok_or_else(|| "login succeeded but no token was returned".to_string())
}

/// List tasks (id / name / status) so the monitor can offer a picker.
#[tauri::command]
pub fn artex_tasks(url: String, token: String) -> Result<serde_json::Value, String> {
    let endpoint = format!("{}/api/tasks", api_base(&url));
    ureq::get(&endpoint)
        .timeout(Duration::from_secs(10))
        .set("Authorization", &format!("Bearer {token}"))
        .call()
        .map_err(|e| format!("tasks request failed: {e}"))?
        .into_json()
        .map_err(|e| format!("could not read tasks response: {e}"))
}

/// Fetch the activity feed for one task incrementally. `since` is the cursor
/// from the previous call (0 for the first poll); the response carries the next
/// cursor plus any new items.
#[tauri::command]
pub fn artex_activity(
    url: String,
    token: String,
    task: String,
    since: i64,
) -> Result<serde_json::Value, String> {
    let endpoint = format!(
        "{}/api/exploration/activity?task={}&since={}&limit=200",
        api_base(&url),
        task,
        since
    );
    ureq::get(&endpoint)
        .timeout(Duration::from_secs(10))
        .set("Authorization", &format!("Bearer {token}"))
        .call()
        .map_err(|e| format!("activity request failed: {e}"))?
        .into_json()
        .map_err(|e| format!("could not read activity response: {e}"))
}
