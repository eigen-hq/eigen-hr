<script lang="ts">
  // The next shift, on the day's page: when, and who else is there.
  import Icon from "@cell/ui/Icon.svelte";
  import { t } from "@cell/app";
  import type { Today } from "../api.ts";
  import { list, soon, times, upper } from "../plan.ts";
  import DayBar, { axis } from "./DayBar.svelte";
  let { shift: s }: { shift: NonNullable<Today["shift"]> } = $props();
</script>

<section class="card">
  <h2 class="ct"><Icon name="calendar" />{t("Deine nächste Schicht", "Your next shift")}<a class="lk end" href="/plan">{t("Zum Plan", "To the plan")}</a></h2>
  <p class="t-title">{upper(soon(s.day).replace(/^(am|on) /, ""))}, {times(s)}</p>
  <p class="says">{s.offered ? t("Du hast sie angeboten. Bis jemand zusagt, bleibt sie deine.", "You offered it. Until somebody says yes it stays yours.") : s.with.length ? t(`Mit ${list(s.with)}.`, `With ${list(s.with)}.`) : t("Du bist in der Zeit allein da.", "You are on your own then.")}</p>
  <DayBar work={[s]} range={axis([s], [360, 1080])} />
</section>

<style>
  .says {
    margin: 4px 0 14px;
  }
</style>
