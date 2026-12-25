<script lang="ts">
  // The child is here. The day, and nothing else that anyone has to know.
  import { Doing, t, tell } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Kid } from "../../api.ts";
  import { iso, longDay } from "../../words.ts";
  let { person, name = "", child, onclose, ondone }: { person?: string; name?: string; child: Kid; onclose: () => void; ondone: () => void } = $props();
  const today = iso(new Date());
  // svelte-ignore state_referenced_locally
  let born = $state(child.born || (child.due! < today ? child.due! : today)), longer = $state(!!child.longer);
  const doing = new Doing();
  const save = () =>
    doing.do(async () => {
      const x = await api.childBorn({ person, born, longer: child.role === "mother" ? longer : undefined });
      const to = x.rests && longDay(x.rests.to);
      tell(name ? (to ? t(`Eingetragen. Der Mutterschutz geht bis zum ${to}.`, `Entered. The protection goes until ${to}.`) : t("Eingetragen.", "Entered.")) : to ? t(`Willkommen auf der Welt. Bis zum ${to} gehört die Zeit euch.`, `Welcome to the world. The time is yours until ${to}.`) : t("Willkommen auf der Welt. Alles Liebe für euch.", "Welcome to the world. All our love to you."), { undo: true });
      ondone();
      onclose();
    }, true);
</script>

<Sheet title={name ? t(`Das Kind von ${name} ist da`, `The child of ${name} is here`) : t("Herzlichen Glückwunsch", "Congratulations")} {onclose}>
  <div class="stack">
    <p class="says">{name ? t("Mit dem Geburtstag rechne ich alle Tage neu aus.", "With the birthday I work out all days anew.") : t("Sag mir nur den Geburtstag, dann stimmen alle Tage. Der Rest hat Zeit.", "Just tell me the birthday, then all days are right. The rest can wait.")}</p>
    <label class="field"><span>{t("Geburtstag", "Birthday")}</span><input type="date" bind:value={born} max={today} required data-first /></label>
    {#if child.role === "mother"}<label class="check"><input type="checkbox" bind:checked={longer} /><span>{t("Zwölf statt acht Wochen Schutz: bei Zwillingen, wenn das Kind sehr früh kam oder eine Behinderung hat. Was davon, braucht niemand zu wissen.", "Twelve weeks of protection instead of eight: for twins, when the child came very early or has a disability. Nobody needs to know which.")}</span></label>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    <button class="b p l" disabled={!born || doing.now} onclick={save}>{t("Eintragen", "Enter it")}</button>
    <button class="b q l" onclick={onclose}>{t("Später", "Later")}</button>
  {/snippet}
</Sheet>
