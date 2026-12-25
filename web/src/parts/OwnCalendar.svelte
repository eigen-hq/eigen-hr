<script lang="ts">
  // One's own shifts and days off in the calendar of the phone, among the settings.
  import { data, Doing, t } from "@cell/app";
  import Calendar from "@cell/app/Calendar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import { api } from "../api.ts";
  const now = data(() => api.getMyCalendar({}));
  const v = $derived(now.value), doing = new Doing(), name = t("Auch wer im Team frei hat", "Also who in the team is off");
  const team = () => doing.do(async () => now.set(await api.keepCalendar({ team: !v!.team })), true);
</script>

<Calendar about={v?.plan ? t("Deine Schichten und freien Tage. Warum du frei hast oder dass du krank bist, steht nie darin.", "Your shifts and days off. Why you are off, or that you are ill, is never in it.") : t("Deine freien Tage, ohne den Grund. Dass du krank bist, steht nie darin.", "Your days off, without the reason. That you are ill is never in it.")} />
{#if v?.leads}
  <section class="card">
    <div class="line"><span><b>{name}</b><small>{t("In deinem Kalender, nur mit Vornamen. Wer krank ist, steht nicht darin.", "In your calendar, by first names only. Who is ill is not in it.")}</small></span><button class="sw" role="switch" aria-checked={v.team} aria-label={name} disabled={doing.now} onclick={team}></button></div>
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </section>
{/if}

<style>
  .line {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
  }
  span {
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
