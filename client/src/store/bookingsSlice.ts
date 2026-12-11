import { createAsyncThunk, createSlice } from '@reduxjs/toolkit';
import { api } from '../api';
import { ApiError } from '../api/client';
import type { Booking } from '../api/types';

export type BookingsState = {
  items: Booking[];
  loading: boolean;
  error: string | null;
  /** The most recent refusal, kept so a screen can offer the waitlist. */
  lastConflict: { code: string; message: string } | null;
  busy: boolean;
};

const initialState: BookingsState = {
  items: [],
  loading: false,
  error: null,
  lastConflict: null,
  busy: false,
};

export const loadBookings = createAsyncThunk<Booking[]>('bookings/load', async () => {
  const response = await api.listBookings();
  return response.bookings;
});

export const holdSlot = createAsyncThunk<
  Booking,
  { resourceId: string; startsAt: string; endsAt: string }
>('bookings/hold', async (input, { rejectWithValue }) => {
  try {
    return await api.createHold({
      resource_id: input.resourceId,
      starts_at: input.startsAt,
      ends_at: input.endsAt,
    });
  } catch (error) {
    if (error instanceof ApiError) {
      return rejectWithValue({ code: error.code, message: error.message });
    }
    return rejectWithValue({ code: 'unknown', message: 'Could not hold the slot.' });
  }
});

export const confirmBooking = createAsyncThunk<Booking, string>(
  'bookings/confirm',
  async (id) => api.confirmBooking(id),
);

export const cancelBooking = createAsyncThunk<Booking, { id: string; reason?: string }>(
  'bookings/cancel',
  async ({ id, reason }) => api.cancelBooking(id, reason),
);

function replace(items: Booking[], booking: Booking): Booking[] {
  const index = items.findIndex((item) => item.id === booking.id);
  if (index === -1) return [booking, ...items];
  const next = items.slice();
  next[index] = booking;
  return next;
}

const slice = createSlice({
  name: 'bookings',
  initialState,
  reducers: {
    clearConflict(state) {
      state.lastConflict = null;
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(loadBookings.pending, (state) => {
        state.loading = true;
        state.error = null;
      })
      .addCase(loadBookings.fulfilled, (state, action) => {
        state.loading = false;
        state.items = action.payload;
      })
      .addCase(loadBookings.rejected, (state, action) => {
        state.loading = false;
        state.error = action.error.message ?? 'Could not load bookings.';
      })
      .addCase(holdSlot.pending, (state) => {
        state.busy = true;
        state.error = null;
        state.lastConflict = null;
      })
      .addCase(holdSlot.fulfilled, (state, action) => {
        state.busy = false;
        state.items = replace(state.items, action.payload);
      })
      .addCase(holdSlot.rejected, (state, action) => {
        state.busy = false;
        const payload = action.payload as { code: string; message: string } | undefined;
        if (payload) {
          state.lastConflict = payload;
        } else {
          state.error = action.error.message ?? 'Could not hold the slot.';
        }
      })
      .addCase(confirmBooking.fulfilled, (state, action) => {
        state.items = replace(state.items, action.payload);
      })
      .addCase(cancelBooking.fulfilled, (state, action) => {
        state.items = replace(state.items, action.payload);
      });
  },
});

export const { clearConflict } = slice.actions;
export default slice.reducer;
