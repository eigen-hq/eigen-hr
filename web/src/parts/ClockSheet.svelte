<script lang="ts">
  // One clock: how it gets onto a tablet, who has a PIN, and closing it.
  import Icon from "@cell/ui/Icon.svelte";
  import { qr } from "@cell/ui/qr";
  import { Doing, first, go, t, tell } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Clock } from "../api.ts";
  let { clock, now = false, onclose, ondone }: { clock: Clock; /** just put up: with its link at once */ now?: boolean; onclose: () => void; ondone: () => void } = $props();
  let url = $state("");
  const doing = new Doing();
  const link = () => doing.do(async () => ((url = (await api.newClockLink({ id: clock.id })).url), ondone()), true);
  // svelte-ignore state_referenced_locally
  if (now) void link();
  const close = () => doing.do(async () => (await api.closeClock({ id: clock.id }), tell(t(`Die Uhr ${clock.name} ist zu. Ihr Link öffnet nichts mehr.`, `The clock ${clock.name} is closed. Its link opens nothing any more.`)), ondone(), onclose()), true);
  const copy = () => navigator.clipboard.writeText(url).then(() => tell(t("Der Link ist kopiert.", "The link is copied.")));
  const dots = $derived(url ? qr(url) : null);
  const path = $derived(dots?.map((row, y) => row.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : "")).join("")).join(""));
  const states: Record<string, () => string> = {
    has: () => t("hat eine PIN", "has a PIN"),
    birthday: () => t("wählt die PIN beim ersten Mal", "picks a PIN the first time"),
    code: () => t("braucht einen Code von dir, in der Akte fehlt der Geburtstag", "needs a code from you, the file has no birthday"),
    "code-out": () => t("hat einen Code und wählt damit eine PIN", "has a code to pick a PIN with"),
    locked: () => t("hat sich zu oft vertippt und braucht einen Code", "mistyped too often and needs a code"),
  };
  // Who cannot get on comes first.
  const people = $derived([...clock.people].sort((a, b) => +/code$|locked/.test(b.state) - +/code$|locked/.test(a.state)));
</script>

<Sheet title={clock.name} {onclose}>
  <div class="stack">
    {#if url}
      {#if path}<svg class="qr" viewBox="-4 -4 {dots!.length + 8} {dots!.length + 8}" role="img" aria-label={t("Code mit dem Link der Uhr", "Code with the clock's link")}><path d={path} /></svg>{/if}
      <ol class="how">
        <li>{t("Halt die Kamera des Tablets auf den Code. Die Uhr geht auf.", "Point the tablet's camera at the code. The clock opens.")}</li>
        <li>{t("Tipp dort auf „Ganzer Bildschirm“, oder leg die Seite auf den Startbildschirm.", "Tap “Full screen” there, or add the page to the home screen.")}</li>
        <li>{t("Steck das Tablet ans Ladegerät. Der Bildschirm bleibt von selbst an.", "Plug the tablet in. The screen stays on by itself.")}</li>
      </ol>
      <p class="says small">{t("Der Link steht nur jetzt hier. Wer ihn hat, sieht die Vornamen auf der Uhr, mehr nicht. Kommt das Tablet weg, schließ die Uhr.", "The link is only here now. Whoever has it sees the first names on the clock and nothing else. If the tablet gets lost, close the clock.")}</p>
    {:else if !now}
      <p class="says">{clock.used ? t("Die Uhr läuft. Für ein anderes Gerät bekommt sie einen neuen Link, der alte gilt dann nicht mehr.", "The clock is running. For another device it gets a new link, the old one stops then.") : t("Die Uhr wartet auf ein Gerät. Hol den Link und öffne ihn dort.", "The clock waits for a device. Get the link and open it there.")}</p>
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
    <h3>{t("Wer sie benutzt", "Who uses it")}</h3>
    <ul>
      {#each people as p (p.id)}
        <li><Avatar name={p.name} size={32} /><span><b>{p.name}</b><small>{states[p.state]?.() ?? ""}</small></span>
          {#if p.state !== "birthday"}<button class="b" aria-label={p.state === "has" ? t(`Neue PIN für ${first(p.name)}`, `New PIN for ${first(p.name)}`) : t(`Code holen für ${first(p.name)}`, `Get a code for ${first(p.name)}`)} onclick={() => go(`/settings?clock=${clock.id}&code=${p.id}`, true)}>{p.state === "has" ? t("Neue PIN", "New PIN") : t("Code holen", "Get a code")}</button>{/if}</li>
      {:else}<li class="mute">{t("Noch niemand. Wer neu ins Team kommt, steht am ersten Tag von selbst auf der Uhr.", "Nobody yet. Whoever joins the team is on the clock by themselves on the first day.")}</li>{/each}
    </ul>
  </div>
  {#snippet foot()}
    {#if url}<button class="b p l" onclick={copy}><Icon name="copy" size={14} />{t("Link kopieren", "Copy the link")}</button>
    {:else}<button class="b l" class:p={!clock.used} disabled={doing.now} onclick={link}><Icon name="lan" size={14} />{clock.used ? t("Neuer Link", "New link") : t("Link holen", "Get the link")}</button>{/if}
    <button class="b q l" disabled={doing.now} onclick={close}>{t("Uhr schließen", "Close the clock")}</button>
  {/snippet}
</Sheet>

<style>
  .qr {
    justify-self: center;
    width: min(16.25rem, 70vw);
    border-radius: var(--r-md);
    background: #fff;
    fill: #000;
    shape-rendering: crispEdges;
  }
  .how {
    display: grid;
    gap: 10px;
    counter-reset: n;
  }
  .how li {
    display: grid;
    grid-template-columns: 28px 1fr;
    gap: 12px;
    line-height: 1.5;
    counter-increment: n;
  }
  .how li::before {
    content: counter(n);
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--field);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  h3 {
    margin-top: 8px;
    font-size: var(--t-lead);
    font-weight: 600;
  }
  ul {
    display: grid;
    gap: 14px;
  }
  ul li {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  li > span {
    flex: 1;
    min-width: 0;
  }
  b {
    font-weight: 500;
  }
  small {
    display: block;
    color: var(--t2);
    font-size: var(--t-sm);
    line-height: 1.4;
  }
</style>
