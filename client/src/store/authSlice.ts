import { createAsyncThunk, createSlice, type PayloadAction } from '@reduxjs/toolkit';
import { api } from '../api';
import { clearSession, currentRefreshToken, loadSession, saveSession } from '../api/session';
import type { Session, User } from '../api/types';

type Status = 'starting' | 'anonymous' | 'authenticated';

export type AuthState = {
  status: Status;
  user: User | null;
  error: string | null;
  busy: boolean;
};

const initialState: AuthState = { status: 'starting', user: null, error: null, busy: false };

export const bootstrap = createAsyncThunk<Session | null>('auth/bootstrap', async () => {
  const session = await loadSession();
  return session;
});

export const signIn = createAsyncThunk<Session, { email: string; password: string }>(
  'auth/signIn',
  async (input, { rejectWithValue }) => {
    try {
      const session = await api.login(input);
      await saveSession(session);
      return session;
    } catch (error) {
      return rejectWithValue(messageOf(error));
    }
  },
);

export const signUp = createAsyncThunk<
  Session,
  { email: string; displayName: string; password: string }
>('auth/signUp', async (input, { rejectWithValue }) => {
  try {
    const session = await api.register({
      email: input.email,
      display_name: input.displayName,
      password: input.password,
    });
    await saveSession(session);
    return session;
  } catch (error) {
    return rejectWithValue(messageOf(error));
  }
});

export const signOut = createAsyncThunk<void>('auth/signOut', async () => {
  const refreshToken = currentRefreshToken();
  if (refreshToken) {
    try {
      await api.logout(refreshToken);
    } catch {
      // A failed revoke is not a reason to keep the user signed in locally.
    }
  }
  await clearSession();
});

const slice = createSlice({
  name: 'auth',
  initialState,
  reducers: {
    sessionExpired(state) {
      state.status = 'anonymous';
      state.user = null;
    },
    clearError(state) {
      state.error = null;
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(bootstrap.fulfilled, (state, action: PayloadAction<Session | null>) => {
        if (action.payload) {
          state.status = 'authenticated';
          state.user = action.payload.user;
        } else {
          state.status = 'anonymous';
        }
      })
      .addCase(bootstrap.rejected, (state) => {
        state.status = 'anonymous';
      })
      .addCase(signIn.pending, (state) => {
        state.busy = true;
        state.error = null;
      })
      .addCase(signIn.fulfilled, (state, action) => {
        state.busy = false;
        state.status = 'authenticated';
        state.user = action.payload.user;
      })
      .addCase(signIn.rejected, (state, action) => {
        state.busy = false;
        state.error = (action.payload as string) ?? 'Sign in failed.';
      })
      .addCase(signUp.pending, (state) => {
        state.busy = true;
        state.error = null;
      })
      .addCase(signUp.fulfilled, (state, action) => {
        state.busy = false;
        state.status = 'authenticated';
        state.user = action.payload.user;
      })
      .addCase(signUp.rejected, (state, action) => {
        state.busy = false;
        state.error = (action.payload as string) ?? 'Could not create the account.';
      })
      .addCase(signOut.fulfilled, (state) => {
        state.status = 'anonymous';
        state.user = null;
      });
  },
});

export const { sessionExpired, clearError } = slice.actions;
export default slice.reducer;

function messageOf(error: unknown): string {
  if (error instanceof Error) return error.message;
  return 'Something went wrong.';
}
