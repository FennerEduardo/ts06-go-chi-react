import { useState, type FormEvent } from 'react';
import { currentSession, signIn, signOut } from '../api/auth';

/** Sign-in of the web app: the token every API client sends (POST /api/v1/auth/login). */
export function SignInPanel() {
  const [user, setUser] = useState(currentSession()?.user);
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      setUser((await signIn(email, password, { baseUrl: import.meta.env.VITE_API_URL ?? '' })).user);
      location.reload();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Sign-in failed');
    }
  }

  if (user)
    return (
      <section aria-label="Sign in">
        <p>
          {user.email} ({user.roles.join(', ')}){' '}
          <button type="button" onClick={() => { signOut(); setUser(undefined); location.reload(); }}>Sign out</button>
        </p>
      </section>
    );
  return (
    <section aria-label="Sign in">
      <form onSubmit={submit}>
        <input type="email" placeholder="Email" value={email} onChange={e => setEmail(e.target.value)} />
        <input type="password" placeholder="Password" value={password} onChange={e => setPassword(e.target.value)} />
        <button type="submit">Sign in</button>
        {error && <p role="alert">{error}</p>}
      </form>
    </section>
  );
}
