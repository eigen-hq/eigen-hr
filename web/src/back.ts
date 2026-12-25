// The line after something that reached somebody: the log takes none of it
// back, but telling them that it is off does, and that is the button here.
import { t, tell, wrong } from "@cell/app";

/** Says it, with what undoes it. */
export const told = (text: string, back: () => Promise<unknown>) =>
  tell(text, { button: { label: t("Rückgängig", "Undo"), press: () => void back().then(() => tell(t("Zurückgenommen.", "Taken back.")), wrong) } });
