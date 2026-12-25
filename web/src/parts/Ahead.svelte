<script lang="ts">
  // Once the first page stands, the others come along, so opening one takes
  // no time: those this person can open, one after the other.
  import type { Me } from "@cell/app";
  import { fetchPage, type Name } from "../routes.svelte.ts";
  let { me }: { me: Me } = $props();
  $effect(() => {
    const names: Name[] = ["time", "leave", "people", "person", "team", "read", "payslip", "paper", "confirmation", "settings"];
    if (me.more.plan) names.push("plan");
    if (me.more.hr || me.more.lead) names.push("jobs", "job", "applicant", "proofs");
    if (me.more.hr) names.push("payroll", "raise");
    names.push("accident");
    let stop = false;
    const wait = setTimeout(async () => {
      // Without a connection they come when they are opened.
      for (const n of names) if (!stop) await fetchPage(n).catch(() => (stop = true));
    }, 600);
    return () => ((stop = true), clearTimeout(wait));
  });
</script>
