const COMMANDS: &[&str] = &[
    "status",
    "probe",
    "connect_vpn",
    "disconnect_vpn",
    "is_installed",
    "open_app",
];

fn main() {
    tauri_plugin::Builder::new(COMMANDS)
        .android_path("android")
        .ios_path("ios")
        .try_build()
        .unwrap();
}
