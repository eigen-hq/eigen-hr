<script lang="ts">
  // The page of an address, as soon as it is here.
  import { Fault as Wrong, t, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import { fetchPage, pages, type Name } from "../routes.svelte.ts";
  let { me, name, give }: { me: Me; name: Name; give: Record<string, unknown> } = $props();
  const Page = $derived(pages.got[name]);
  let lost = $state(false);
  // A new version takes the old files along. The page then begins anew, once:
  // whoever goes to another page has nothing open that could get lost.
  const anew = () => {
    if (!navigator.onLine || sessionStorage.getItem("anew") === location.href) return void (lost = true);
    sessionStorage.setItem("anew", location.href);
    location.reload();
  };
  $effect.pre(() => {
    lost = false;
    fetchPage(name).then(() => sessionStorage.removeItem("anew"), anew);
  });
</script>

{#if Page}<Page {me} {...give} />
{:else if lost}<div class="page"><Fault fault={new Wrong({ error: t("Diese Seite kam nicht an.", "This page did not arrive."), detail: t("Wahrscheinlich ist gerade kein Netz da. Verloren ist nichts.", "There is probably no connection right now. Nothing is lost.") })} again={() => location.reload()} /></div>{/if}
