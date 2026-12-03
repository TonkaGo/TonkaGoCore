// Error message helper shared by the studio tabs.
import { ApiError } from "../../api/client";

export function messageOf(err: unknown): string {
  if (err instanceof ApiError) {
    if (Object.keys(err.fields).length > 0) {
      const details = Object.entries(err.fields)
        .map(([field, codes]) => `${field}: ${codes.join(", ")}`)
        .join("; ");
      return `${err.message} (${details})`;
    }
    return err.message;
  }
  if (err instanceof Error) {
    return err.message;
  }
  return "Aktion fehlgeschlagen.";
}
