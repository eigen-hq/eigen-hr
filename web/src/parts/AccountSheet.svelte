<script lang="ts">
  // No mail could go out, so someone hands the first password over: what to
  // pass on, in one go, and the step is done.
  import Icon from "@cell/ui/Icon.svelte";
  import { Doing, first, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import type { Handover } from "../account.ts";
  import { api } from "../api.ts";
  let { a, step, onclose, ondone }: { a: Handover; step?: string; onclose: () => void; ondone: () => void } = $props();
  const doing = new Doing();
  const lines = $derived<[string, string][]>([
    [t("Adresse", "Address"), location.origin],
    [t("Benutzername", "Username"), a.username],
    [t("Passwort für das erste Mal", "Password for the first time"), a.password],
  ]);
  const copy = () => doing.do(async () => (await navigator.clipboard.writeText(lines.map(([k, v]) => `${k}: ${v}`).join("\n")), tell(t("Kopiert.", "Copied."))));
  const over = () =>
    doing.do(async () => {
      if (step) await api.tickStep({ id: step });
      tell(t(`Gut. Beim ersten Anmelden wählt ${first(a.name)} ein eigenes Passwort.`, `Good. ${first(a.name)} chooses a password of their own when they first sign in.`));
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={t(`Das Konto für ${first(a.name)} ist da`, `The account for ${first(a.name)} is there`)} {onclose}>
  <div class="stack">
    <p class="says">{t(`Eine Einladung per Mail konnte ich nicht schicken. Gib ${first(a.name)} diese drei Zeilen selbst, am besten persönlich. Das Passwort steht nur jetzt hier, mit einer neuen Einladung gibt es ein neues.`, `I could not send an invitation by mail. Give ${first(a.name)} these three lines yourself, best in person. The password is only here now, a new invitation brings a new one.`)}</p>
    <dl class="card">{#each lines as [k, v] (k)}<div><dt>{k}</dt><dd>{v}</dd></div>{/each}</dl>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={doing.now} onclick={over}>{t("Ich habe es übergeben", "I have handed it over")}</button>
    <button class="b l" disabled={doing.now} onclick={copy}><Icon name="copy" size={14} />{t("Kopieren", "Copy")}</button>
  {/snippet}
</Sheet>

<style>
  dl {
    display: grid;
    gap: 14px;
    margin: 0;
    padding: var(--s4) var(--s5);
  }
  dt {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  dd {
    margin: 2px 0 0;
    font-weight: 500;
    overflow-wrap: anywhere;
    user-select: all;
  }
</style>
