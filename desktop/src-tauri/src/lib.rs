//! ARTEX Desktop — a thin native shell over the ARTEX web panel.
//!
//! The app is deliberately a *thin client*: it does not reimplement any of the
//! panel. A small static launcher (../ui) collects the ARTEX server URL (local
//! or remote), reports whether Docker is present, and then navigates the webview
//! to the panel, which serves its own UI and handles its own login. The Rust
//! side exposes only a few std-only helper commands; see `commands`.

mod commands;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            commands::detect_docker,
            commands::probe_server,
            commands::load_config,
            commands::save_config,
            commands::artex_login,
            commands::artex_tasks,
            commands::artex_activity,
        ])
        .run(tauri::generate_context!())
        .expect("error while running the ARTEX Desktop application");
}
