// Users tab of the Verwaltungsbereich: list, create, edit (profile +
// active flag) and password resets. Requires the users.manage permission.
import { useEffect, useState } from "react";

import { ApiError } from "../../api/client";
import { apiFetch, apiJson } from "../../api/client";
import { useAuthStore } from "../auth/authStore";
import { messageOf } from "./messages";

interface StudioUser {
  id: number;
  username: string;
  email: string;
  display_name: string;
  language: string;
  is_admin: boolean;
  active: boolean;
}

export function UsersTab() {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const [users, setUsers] = useState<StudioUser[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [newUser, setNewUser] = useState({ username: "", email: "", display_name: "", password: "", is_admin: false });
  const [showCreate, setShowCreate] = useState(false);
  const [editing, setEditing] = useState<StudioUser | null>(null);
  const [newPassword, setNewPassword] = useState("");

  const load = () => {
    void apiJson<StudioUser[]>("/users")
      .then(setUsers)
      .catch((err) => setError(messageOf(err)));
  };

  useEffect(load, []);

  const create = async () => {
    setError(null);
    setNotice(null);
    try {
      await apiJson<StudioUser>("/users", {
        method: "POST",
        body: JSON.stringify(newUser),
      }, csrfToken ?? "");
      setNewUser({ username: "", email: "", display_name: "", password: "", is_admin: false });
      setShowCreate(false);
      setNotice("Benutzer angelegt.");
      load();
    } catch (err) {
      setError(messageOf(err));
    }
  };

  const saveEditing = async () => {
    if (!editing) {
      return;
    }
    setError(null);
    setNotice(null);
    try {
      await apiFetch(`/users/${editing.id}`, {
        method: "PUT",
        body: JSON.stringify({
          email: editing.email,
          display_name: editing.display_name,
          language: editing.language,
          active: editing.active,
        }),
      }, csrfToken ?? "");
      setEditing(null);
      setNotice("Benutzer gespeichert.");
      load();
    } catch (err) {
      setError(messageOf(err));
    }
  };

  const resetPassword = async (user: StudioUser) => {
    if (newPassword.length < 8) {
      setError("Das Passwort muss mindestens 8 Zeichen haben.");
      return;
    }
    setError(null);
    try {
      await apiFetch(`/users/${user.id}/password`, {
        method: "POST",
        body: JSON.stringify({ password: newPassword }),
      }, csrfToken ?? "");
      setNewPassword("");
      setNotice(`Passwort für ${user.username} gesetzt.`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Aktion fehlgeschlagen.");
    }
  };

  return (
    <div className="users-tab">
      <h2>Benutzer</h2>
      {error && <p role="alert">{error}</p>}
      {notice && <p className="ok">{notice}</p>}
      <button type="button" onClick={() => setShowCreate(!showCreate)}>
        {showCreate ? "Abbrechen" : "+ Neuer Benutzer"}
      </button>
      {showCreate && (
        <div className="user-form">
          <label>
            Benutzername
            <input value={newUser.username} onChange={(event) => setNewUser({ ...newUser, username: event.target.value })} />
          </label>
          <label>
            E-Mail
            <input value={newUser.email} onChange={(event) => setNewUser({ ...newUser, email: event.target.value })} />
          </label>
          <label>
            Anzeigename
            <input value={newUser.display_name} onChange={(event) => setNewUser({ ...newUser, display_name: event.target.value })} />
          </label>
          <label>
            Initiales Passwort (min. 8 Zeichen)
            <input
              type="password"
              value={newUser.password}
              onChange={(event) => setNewUser({ ...newUser, password: event.target.value })}
            />
          </label>
          <label className="checkbox">
            <input
              type="checkbox"
              checked={newUser.is_admin}
              onChange={(event) => setNewUser({ ...newUser, is_admin: event.target.checked })}
            />
            Administrator
          </label>
          <button type="button" onClick={() => void create()}>
            Anlegen
          </button>
        </div>
      )}
      <table>
        <thead>
          <tr>
            <th>Benutzer</th>
            <th>E-Mail</th>
            <th>Admin</th>
            <th>Aktiv</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {users.map((user) => (
            <tr key={user.id}>
              <td>
                {user.display_name} ({user.username})
              </td>
              <td>{user.email}</td>
              <td>{user.is_admin ? "✓" : ""}</td>
              <td>{user.active ? "✓" : ""}</td>
              <td>
                <button type="button" onClick={() => setEditing({ ...user })}>
                  Bearbeiten
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {editing && (
        <div className="user-form">
          <h3>{editing.username} bearbeiten</h3>
          <label>
            E-Mail
            <input value={editing.email} onChange={(event) => setEditing({ ...editing, email: event.target.value })} />
          </label>
          <label>
            Anzeigename
            <input
              value={editing.display_name}
              onChange={(event) => setEditing({ ...editing, display_name: event.target.value })}
            />
          </label>
          <label>
            Sprache
            <input value={editing.language} onChange={(event) => setEditing({ ...editing, language: event.target.value })} />
          </label>
          <label className="checkbox">
            <input
              type="checkbox"
              checked={editing.active}
              onChange={(event) => setEditing({ ...editing, active: event.target.checked })}
            />
            Aktiv (deaktivierte Benutzer können sich nicht anmelden)
          </label>
          <div className="actions">
            <button type="button" onClick={() => void saveEditing()}>
              Speichern
            </button>
            <button type="button" onClick={() => setEditing(null)}>
              Abbrechen
            </button>
          </div>
          <h4>Passwort zurücksetzen</h4>
          <label>
            Neues Passwort (min. 8 Zeichen)
            <input type="password" value={newPassword} onChange={(event) => setNewPassword(event.target.value)} />
          </label>
          <button type="button" onClick={() => void resetPassword(editing)}>
            Passwort setzen
          </button>
        </div>
      )}
    </div>
  );
}
