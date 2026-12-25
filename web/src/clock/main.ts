// The clock on the wall: a page of its own, so an old phone loads nothing of
// the rest of the app.
import "@cell/app/tone";
import "@cell/ui/keyboard";
import { theme } from "@cell/ui/theme";
import "@cell/ui/tokens.css";
import "@cell/ui/base.css";
import "@fontsource-variable/plus-jakarta-sans";
import "@cell/app/app.css";
import "../hr.css";
import { mount } from "svelte";
import Clock from "./Clock.svelte";

// Nobody chooses a look on a tablet everyone uses: it goes with the device.
try {
  if (!localStorage.getItem("cell.look")) theme.setMode("system");
} catch {
  // A browser that keeps nothing shows the default.
}
mount(Clock, { target: document.getElementById("app")! });
