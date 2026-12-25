<script lang="ts">
  // One's own shifts and days off on the phone, by themselves. The address is
  // a secret: it stands here once, right after it was made.
  import Icon from "@cell/ui/Icon.svelte";
  import { qr } from "@cell/ui/qr";
  import { data, Doing, t, tell, when } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api } from "../api.ts";
  let { onclose }: { onclose: () => void } = $props();
  const now = data(() => api.getMyCalendar({}));
  const v = $derived(now.value);
  let url = $state(""), team = $state(false);
  const doing = new Doing();
  const make = () => doing.do(async () => ((url = (await api.newCalendarLink({ team: v?.on ? v.team : team })).url), now.again()), true);
  const withTeam = () => (v?.on ? doing.do(async () => now.set(await api.keepCalendar({ team: !v.team })), true) : (team = !team));
  const off = () => doing.do(async () => (await api.keepCalendar({ off: true }), tell(t("Ausgeschaltet. Auf dem Telefon kannst du den Kalender jetzt löschen.", "Switched off. You can delete the calendar on your phone now.")), onclose()), true);
  const copy = (says: string) => navigator.clipboard.writeText(url).then(() => tell(says));
  // webcal:// opens the calendar of an iPhone or a Mac instead of the browser.
  const subscribe = (u: string) => u.replace(/^https?:/, "webcal:");
  const dots = $derived(url ? qr(subscribe(url)) : null);
  const path = $derived(dots?.map((row, y) => row.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : "")).join("")).join(""));
  const ua = navigator.userAgent, touch = navigator.maxTouchPoints > 1;
  const on = /iPhone|iPad/.test(ua) || (/Macintosh/.test(ua) && touch) ? "iphone" : /Android/.test(ua) ? "android" : /Macintosh/.test(ua) ? "mac" : "computer";
  const what = $derived(v?.plan ? t("Deine Schichten und freien Tage", "Your shifts and days off") : t("Deine freien Tage", "Your days off"));
  const sees = $derived(v?.plan ? t("sieht, wann du arbeitest und wann du frei hast", "sees when you work and when you are off") : t("sieht, wann du frei hast", "sees when you are off"));
</script>

<Sheet title={t("In deinen Kalender", "Into your calendar")} {onclose}>
  <div class="stack">
    {#if now.fault}<Fault fault={now.fault} again={now.again} />
    {:else if !v}<div class="wait tall"></div>
    {:else if url}
      {#if on === "android"}
        <p class="says">{t("Kopier die Adresse und füg sie in deinem Kalender ein.", "Copy the address and paste it into your calendar.")}</p>
      {:else if on === "iphone"}
        <p class="says">{t(`Tipp unten auf „Im Kalender öffnen“ und dann auf „Abonnieren“. ${what} kommen von da an von selbst.`, `Tap “Open in the calendar” below and then “Subscribe”. ${what} arrive by themselves from then on.`)}</p>
      {:else}
        {#if path}<svg class="qr" viewBox="-4 -4 {dots!.length + 8} {dots!.length + 8}" role="img" aria-label={t("Code mit deiner Adresse", "Code with your address")}><path d={path} /></svg>{/if}
        <p class="says mid">{t("iPhone: Halt die Kamera auf den Code und tipp auf „Abonnieren“.", "iPhone: point the camera at the code and tap “Subscribe”.")}</p>
      {/if}
      <ul>
        {#if on === "mac"}<li><span><b>{t("Dieser Mac", "This Mac")}</b><small>{t("Der Kalender geht auf und fragt, ob du abonnieren willst.", "The calendar opens and asks whether to subscribe.")}</small></span><a class="b" href={subscribe(url)}>{t("Öffnen", "Open")}</a></li>{/if}
        {#if on === "mac" || on === "computer"}<li><span><b>{t("Google und Android", "Google and Android")}</b><small>{t("Die Adresse ist dann schon kopiert. Füg sie dort ein.", "The address is copied by then. Paste it there.")}</small></span><a class="b" href="https://calendar.google.com/calendar/u/0/r/settings/addbyurl" target="_blank" rel="noreferrer" onclick={() => void copy(t("Die Adresse ist kopiert. Füg sie bei Google ein.", "The address is copied. Paste it at Google."))}>{t("Zu Google", "To Google")}</a></li>{/if}
        <li><span><b>{t("Outlook und andere", "Outlook and others")}</b><small>{t("Such dort nach „Kalender abonnieren“.", "Look for “Subscribe to a calendar” there.")}</small></span><button class="b" onclick={() => copy(t("Die Adresse ist kopiert.", "The address is copied."))}><Icon name="copy" size={13} />{t("Kopieren", "Copy")}</button></li>
      </ul>
      <p class="says small">{t(`Wer die Adresse hat, ${sees}. Gib sie nicht weiter. Sie steht nur jetzt hier.`, `Whoever has the address ${sees}. Do not pass it on. It is only here now.`)}</p>
      <p class="says small">{t("Kalender schauen nur ein paar Mal am Tag nach. Ändert sich etwas ganz kurzfristig, stimmt, was hier steht.", "Calendars look only a few times a day. When something changes at the last minute, go by what stands here.")}</p>
    {:else if v.on}
      <p class="t-title">{v.used ? t("Dein Kalender läuft", "Your calendar is running") : t("Noch hat kein Kalender nachgeschaut", "No calendar has looked yet")}</p>
      <p class="says">{v.used ? t(`Zuletzt nachgeschaut: ${when(v.used)}. ${what} kommen von selbst.`, `Last looked: ${when(v.used)}. ${what} arrive by themselves.`) : t("Hast du die Adresse nicht mehr, hol dir eine neue.", "If you no longer have the address, get a new one.")}</p>
      <p class="says small">{t("Für ein anderes Gerät brauchst du eine neue Adresse. Die alte gilt dann nicht mehr.", "For another device you need a new address. The old one stops then.")}</p>
    {:else}
      {#if on === "android"}<p class="says">{t("Nutzt du den Kalender von Google? Dann öffne diese Seite an einem Computer, nur dort nimmt Google etwas Neues an. Auf deinem Telefon erscheint es danach von selbst.", "Do you use the calendar of Google? Then open this page on a computer, Google takes something new only there. It appears on your phone by itself afterwards.")}</p>{/if}
      <p class="says">{t(`${what} stehen dann im Kalender auf deinem Telefon. Ändert sich etwas, ändert es sich dort von selbst.`, `${what} are then in the calendar on your phone. When something changes, it changes there by itself.`)}</p>
      <p class="says small">{t(`Dafür bekommst du eine eigene Adresse. Wer sie hat, ${sees}. Warum du frei hast oder dass du krank bist, steht nie darin.`, `You get an address of your own for it. Whoever has it ${sees}. Why you are off, or that you are ill, is never in it.`)}</p>
    {/if}
    {#if v?.leads && !url}
      {@const name = t("Auch wer im Team frei hat", "Also who in the team is off")}
      <div class="sw-row"><span><b>{name}</b><small>{t("Nur die Vornamen. Wer krank ist, steht nicht darin.", "First names only. Who is ill is not in it.")}</small></span><button class="sw" role="switch" aria-checked={v.on ? v.team : team} aria-label={name} disabled={doing.now} onclick={withTeam}></button></div>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    {#if url}
      {#if on === "iphone"}<a class="b p l" href={subscribe(url)}><Icon name="calendar" size={14} />{t("Im Kalender öffnen", "Open in the calendar")}</a>{/if}
      <button class="b l" class:q={on === "iphone"} onclick={onclose}>{t("Fertig", "Done")}</button>
    {:else if v?.on}
      <button class="b l" class:p={!v.used} disabled={doing.now} onclick={make}>{t("Neue Adresse", "New address")}</button>
      <button class="b q l" disabled={doing.now} onclick={off}>{t("Ausschalten", "Switch off")}</button>
    {:else if v}
      <button class="b l" class:p={on !== "android"} disabled={doing.now} onclick={make}>{on === "android" ? t("Für einen anderen Kalender", "For another calendar") : t("Einschalten", "Switch on")}</button>
    {/if}
  {/snippet}
</Sheet>

<style>
  .tall {
    height: 160px;
  }
  .qr {
    justify-self: center;
    width: min(220px, 60vw);
    border-radius: var(--r-md);
    background: #fff;
    fill: #000;
    shape-rendering: crispEdges;
  }
  .mid {
    text-align: center;
  }
  ul {
    display: grid;
    gap: 16px;
    margin: 6px 0;
  }
  li,
  .sw-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
  }
  li > span,
  .sw-row > span {
    flex: 1;
    min-width: 0;
  }
  b {
    font-weight: 500;
  }
  li small,
  .sw-row small {
    display: block;
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.4;
  }
</style>
