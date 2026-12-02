import { toHref } from "../lib/skeleton/router.js";
import { loadJS } from "../helpers/loader.js";
import { init as setup_translation } from "../locales/index.js";
import { init as setup_config } from "../model/config.js";
import { init as setup_plugin } from "../model/plugin.js";
import { init as setup_cache } from "../pages/filespage/cache.js";
import { report } from "../helpers/log.js";
import { $error } from "./common.js";

export default async function main() {
    try {
        await Promise.all([
            setup_config().then((config) => Promise.all([
                setup_title(config),
                window.self === window.top ? verify_origin(config) : verify_iframe_origin(config),
            ])),
            setup_translation(),
            setup_xdg_open(),
            setup_device(),
            setup_blue_death_screen(),
            setup_history(),
            setup_polyfill(),
            setup_plugin(),
            setup_cache(),
        ]);
        window.dispatchEvent(new window.Event("pagechange"));
    } catch (err) {
        console.error(err);
        const msg = window.navigator.onLine === false ? "OFFLINE" : (err instanceof Error && err.message) || "CAN'T LOAD";
        report(msg, err, location.href);
        $error(msg);
    }
}

/// /////////////////////////////////////////
async function setup_xdg_open() {
    window.overrides = {};
    return loadJS(import.meta.url, toHref("/overrides/xdg-open.js"));
}

async function setup_device() {
    const className = "ontouchstart" in window ? "touch-yes" : "touch-no";
    document.body.classList.add(className);
    // The theme toggle is non-essential chrome; never let it block boot.
    try {
        setup_theme();
    } catch (err) {
        console.error("theme setup failed", err);
    }
}

// Theme preference: "auto" (follow the OS, the default), "light" or "dark".
// The choice is persisted so a user is no longer locked to prefers-color-scheme,
// while "auto" keeps reacting live to OS changes. Exposed on window so a future
// settings UI can drive it; a small toggle is injected below for front-office
// pages (skipped when embedded in an iframe).
const THEME_KEY = "filestash_theme";
const THEME_ORDER = ["auto", "light", "dark"];

function getTheme() {
    try {
        const v = window.localStorage.getItem(THEME_KEY);
        if (THEME_ORDER.indexOf(v) !== -1) return v;
    } catch (err) { /* private mode / blocked storage */ }
    return "auto";
}

function prefersDark() {
    return !!(window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches);
}

function applyTheme(pref) {
    const dark = pref === "dark" || (pref === "auto" && prefersDark());
    document.body.classList.toggle("dark-mode", dark);
}

function setTheme(pref) {
    if (THEME_ORDER.indexOf(pref) === -1) pref = "auto";
    try {
        if (pref === "auto") window.localStorage.removeItem(THEME_KEY);
        else window.localStorage.setItem(THEME_KEY, pref);
    } catch (err) { /* ignore: still applies for this page */ }
    applyTheme(pref);
    window.dispatchEvent(new window.CustomEvent("themechange", { detail: pref }));
}

window.getTheme = getTheme;
window.setTheme = setTheme;

function setup_theme() {
    applyTheme(getTheme());
    // Keep following the OS, but only while the preference is "auto".
    if (window.matchMedia) {
        window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", function() {
            if (getTheme() === "auto") applyTheme("auto");
        });
    }
    if (window.self !== window.top) return; // don't inject chrome into embeds
    setup_theme_toggle();
}

const THEME_ICON = {
    auto: '<svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" aria-hidden="true"><path d="M12 2a10 10 0 1 0 0 20V2z"/><path fill="none" stroke="currentColor" stroke-width="1.5" d="M12 2a10 10 0 1 1 0 20A10 10 0 0 1 12 2z"/></svg>',
    light: '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><circle cx="12" cy="12" r="4.2"/><path d="M12 2v2.5M12 19.5V22M2 12h2.5M19.5 12H22M4.9 4.9l1.8 1.8M17.3 17.3l1.8 1.8M19.1 4.9l-1.8 1.8M6.7 17.3l-1.8 1.8"/></svg>',
    dark: '<svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" aria-hidden="true"><path d="M20 14.5A8 8 0 0 1 9.5 4a7 7 0 1 0 10.5 10.5z"/></svg>',
};
const THEME_LABEL = { auto: "Theme: Auto (follow system)", light: "Theme: Light", dark: "Theme: Dark" };

function setup_theme_toggle() {
    if (document.getElementById("theme-toggle")) return;
    const style = document.createElement("style");
    style.textContent = `
#theme-toggle {
    position: fixed; left: 12px; bottom: 12px; z-index: 9999;
    width: 38px; height: 38px; padding: 0; border-radius: 50%;
    display: flex; align-items: center; justify-content: center;
    cursor: pointer; opacity: 0.55; transition: opacity .15s ease, background .15s ease;
    background: var(--bg-color, #f9f9fa); color: var(--color, #343637);
    border: 1px solid var(--border, rgba(198,200,204,0.25));
    box-shadow: 0 1px 4px rgba(0,0,0,0.18);
}
#theme-toggle:hover, #theme-toggle:focus-visible { opacity: 1; outline: none; }
@media print { #theme-toggle { display: none !important; } }`;
    document.head.appendChild(style);

    const btn = document.createElement("button");
    btn.id = "theme-toggle";
    btn.type = "button";
    const paint = () => {
        const pref = getTheme();
        btn.innerHTML = THEME_ICON[pref];
        btn.title = THEME_LABEL[pref];
        btn.setAttribute("aria-label", THEME_LABEL[pref]);
    };
    btn.addEventListener("click", () => {
        const next = THEME_ORDER[(THEME_ORDER.indexOf(getTheme()) + 1) % THEME_ORDER.length];
        setTheme(next);
    });
    window.addEventListener("themechange", paint);
    paint();
    document.body.appendChild(btn);
}

async function setup_blue_death_screen() {
    window.onerror = function(msg, url, lineNo, colNo, error) {
        report(msg, error, url, lineNo, colNo);
        $error(msg);
        if ("serviceWorker" in navigator) navigator.serviceWorker
            .getRegistrations()
            .then((registrations) => {
                for (const registration of registrations) {
                    registration.unregister();
                }
            });
    };
}

async function setup_history() {
    window.history.replaceState({}, "");
}

async function setup_title(config) {
    document.title = config["name"] || "Filestash";
}

async function setup_polyfill() {
    if (!("replaceChildren" in document.body)) {
        await loadJS(import.meta.url, "../lib/polyfill.js");
    }
}

async function verify_origin(config) {
    const origin = config["origin"];
    // happy path
    if (!origin) return;
    else if (location.origin === origin) return;
    // non happy path
    const u = new URL(origin);
    if (u.host === location.host) return;
    else if (u.hostname === location.hostname) return;
    setTimeout(() => {
        location.href = origin + location.pathname + location.search;
    }, 1000);
    throw new Error("Redirecting to " + origin);
}

async function verify_iframe_origin(_) {
    // TODO: const origin = document.location.ancestorOrigins[0]
    // should we verify iframe origin client side on top of frame ancestor? Until prooven wrong, no.
}

// Boot last: run main() only after every module-level declaration above
// (including the theme constants used during setup) has been initialised.
// Calling it earlier put those `const`s in the temporal dead zone.
await main();
