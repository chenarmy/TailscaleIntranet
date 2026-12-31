use std::path::PathBuf;

const COMMANDS: &[&str] = &[
    "status",
    "probe",
    "resolve_host",
    "connect_vpn",
    "disconnect_vpn",
    "logout_vpn",
    "open_browser",
    "close_browser",
    "check_update",
    "install_update",
    // Built-in Tauri mobile Plugin.kt / Plugin.swift event listener commands invoked by
    // addPluginListener / PluginListener.unregister() and forwarded via lowerCamelCase.
    "register_listener",
    "remove_listener",
];

fn main() {
    tauri_plugin::Builder::new(COMMANDS)
        .android_path("android")
        .ios_path("ios")
        .try_build()
        .unwrap();

    println!("cargo:rerun-if-env-changed=TSNET_BRIDGE_LIB_DIR");

    let target_os = std::env::var("CARGO_CFG_TARGET_OS").unwrap_or_default();
    if target_os == "android" || target_os == "ios" {
        let target = std::env::var("TARGET").unwrap_or_default();
        let manifest_dir =
            PathBuf::from(std::env::var("CARGO_MANIFEST_DIR").expect("CARGO_MANIFEST_DIR"));
        let lib_dir = std::env::var_os("TSNET_BRIDGE_LIB_DIR")
            .map(PathBuf::from)
            .unwrap_or_else(|| manifest_dir.join("prebuilt").join(&target));

        println!("cargo:rustc-link-search=native={}", lib_dir.display());

        if target_os == "android" {
            println!("cargo:rerun-if-changed={}", lib_dir.join("libtsnetbridge.so").display());
            println!("cargo:rustc-link-lib=dylib=tsnetbridge");
            println!("cargo:rustc-link-lib=log");
        } else if target_os == "ios" {
            println!("cargo:rerun-if-changed={}", lib_dir.join("libtsnetbridge.a").display());
            println!("cargo:rustc-link-lib=static=tsnetbridge");
            println!("cargo:rustc-link-lib=framework=CoreFoundation");
            println!("cargo:rustc-link-lib=framework=Security");
            println!("cargo:rustc-link-lib=framework=Network");
            println!("cargo:rustc-link-lib=framework=SystemConfiguration");
            println!("cargo:rustc-link-lib=resolv");
        }
    }
}
