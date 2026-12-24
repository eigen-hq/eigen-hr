// Someone gets their account: what came of it, in one sentence, or the
// password to hand over when no mail could go out.
import { first, t, tell } from "@cell/app";
import { api } from "./api.ts";
export type Handover = { person: string; name: string; username: string; password: string };

export async function openAccount(person: string, name: string): Promise<Handover | undefined> {
  const a = await api.openAccount({ person }), n = first(name);
  if (a.password) return { person, name, username: a.username, password: a.password };
  if (a.asked) tell(t("Konten legt bei euch die IT an. Ich habe sie gerade darum gebeten.", "Accounts are up to your IT. I have just asked them."));
  else if (a.in) tell(t(`${n} meldet sich schon mit dem eigenen Konto an, es ist nichts zu tun.`, `${n} signs in with their account already, there is nothing to do.`));
  else tell(t(`Das Konto ist da, die Einladung an ${n} ist unterwegs.`, `The account is there, the invitation to ${n} is on its way.`));
}
