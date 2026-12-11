import { useState } from 'react';
import { StyleSheet, Text, TextInput, View } from 'react-native';
import { Screen } from '../components/Screen';
import { ActionButton, Hairline, Label } from '../components/primitives';
import { useAppDispatch, useAppSelector } from '../store';
import { signIn, signUp } from '../store/authSlice';
import { color, font, space } from '../theme/tokens';

export function SignInScreen() {
  const dispatch = useAppDispatch();
  const { busy, error } = useAppSelector((state) => state.auth);
  const [creating, setCreating] = useState(false);
  const [email, setEmail] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [password, setPassword] = useState('');

  const submit = () => {
    if (creating) {
      void dispatch(signUp({ email: email.trim(), displayName: displayName.trim(), password }));
      return;
    }
    void dispatch(signIn({ email: email.trim(), password }));
  };

  return (
    <Screen context="Tenure" title={creating ? 'Create an account' : 'Sign in'}>
      <View style={styles.form}>
        <View style={styles.fieldGroup}>
          <Label>Email</Label>
          <TextInput
            value={email}
            onChangeText={setEmail}
            autoCapitalize="none"
            autoComplete="email"
            keyboardType="email-address"
            placeholder="you@example.com"
            placeholderTextColor={color.inkFaint}
            style={styles.input}
          />
        </View>
        <Hairline />
        {creating ? (
          <>
            <View style={styles.fieldGroup}>
              <Label>Name</Label>
              <TextInput
                value={displayName}
                onChangeText={setDisplayName}
                autoCapitalize="words"
                placeholder="Your name"
                placeholderTextColor={color.inkFaint}
                style={styles.input}
              />
            </View>
            <Hairline />
          </>
        ) : null}
        <View style={styles.fieldGroup}>
          <Label>Password</Label>
          <TextInput
            value={password}
            onChangeText={setPassword}
            secureTextEntry
            autoCapitalize="none"
            placeholder={creating ? 'At least 10 characters' : ''}
            placeholderTextColor={color.inkFaint}
            style={styles.input}
            onSubmitEditing={submit}
          />
        </View>
        <Hairline />

        {error ? <Text style={styles.error}>{error}</Text> : null}

        <View style={styles.actions}>
          <ActionButton
            title={creating ? 'Create account' : 'Sign in'}
            onPress={submit}
            disabled={busy || email.length === 0 || password.length === 0}
          />
          <ActionButton
            title={creating ? 'I already have an account' : 'Create an account'}
            kind="ghost"
            onPress={() => setCreating((value) => !value)}
          />
        </View>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  form: { paddingHorizontal: space.lg, paddingTop: space.lg },
  fieldGroup: { paddingVertical: space.md },
  input: {
    color: color.ink,
    fontSize: 16,
    paddingTop: space.xs,
    paddingVertical: space.xs,
  },
  error: {
    color: color.danger,
    fontSize: font.body,
    paddingTop: space.md,
  },
  actions: { paddingTop: space.xl, gap: space.sm },
});
