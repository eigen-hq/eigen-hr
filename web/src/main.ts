// First: it says light or dark before the look is worked out.
import "@cell/app/tone";
import "@cell/ui/theme";
import "@cell/ui/tokens.css";
import "@cell/ui/base.css";
import "@fontsource-variable/plus-jakarta-sans";
import "@cell/app/app.css";
import "./hr.css";
import { mount } from "svelte";
import App from "./App.svelte";

mount(App, { target: document.getElementById("app")! });
