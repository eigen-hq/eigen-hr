// Who looks after people here, by name: the one to ask.
import { api } from "../api.ts";
export async function looksAfter() {
  const [r, l] = await Promise.all([api.getRules({}), api.listStaff({})]);
  return l.people.filter((p) => r.settings.hr.includes(p.id));
}
