<script lang="ts">
  // Who answers while a lead is away. It works without a word: then it goes to
  // who leads them. So it says who that is, and lets them name somebody else.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, first, t, tell } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { api } from "../api.ts";
  import { count } from "../words.ts";
  let { me }: { me: string } = $props();
  const who = data(() => api.getStandIn({}), ["standins", "absences", "people"]);
  const staff = data(() => api.listStaff({}), ["people"]);
  const all = $derived((staff.value?.people ?? []).filter((p) => p.id !== me && p.mail && p.stage === "here"));
  const doing = new Doing();
  const keep = (id: string) => doing.do(async () => (who.set(await api.keepStandIn({ standIn: id || undefined })), tell(t("Gemerkt.", "Noted."), { undo: true })));
  const s = $derived(who.value);
</script>

{#if s?.leads}
  <section class="card">
    <h2 class="ct"><Icon name="team" />{s.now ? t("Während du weg bist", "While you are away") : t("Wenn du weg bist", "When you are away")}</h2>
    <div class="l">
      <Avatar name={s.answers || "?"} size={40} />
      <p class="says">{t(`Fragen aus deinem Team ${s.now ? "gehen gerade" : "gehen dann"} an ${s.answers || "die Menschen, die sich um das Personal kümmern"}. Das gilt für ${count(s.leads, { de: "Menschen", en: "" }, { de: "Menschen", en: "" })}, und nur solange du mehr als zwei Tage weg bist.`, `Questions from your team ${s.now ? "go" : "then go"} to ${s.answers || "who looks after people"}. It holds for ${count(s.leads, { de: "", en: "person" }, { de: "", en: "people" })}, and only while you are away for more than two days.`)}</p>
    </div>
    <label class="field"><span>{t("Jemand anderes übernimmt", "Somebody else takes over")}</span><select value={s.standIn ?? ""} disabled={doing.now} onchange={(e) => keep(e.currentTarget.value)}><option value="">{t("Niemand Bestimmtes", "Nobody in particular")}</option>{#each all as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select></label>
    {#if s.standIn}<p class="mute small">{t(`${first(s.answers ?? "")} sieht dann, was du siehst: Urlaub und Zeiten, kein Gehalt.`, `${first(s.answers ?? "")} then sees what you see: leave and hours, no pay.`)}</p>{/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </section>
{/if}

<style>
  .l {
    display: flex;
    align-items: center;
    gap: 14px;
    margin-bottom: 16px;
  }
  .small {
    margin-top: 10px;
  }
</style>
