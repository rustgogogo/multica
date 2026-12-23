/**
 * Tailscale key configuration subscreen — input, save, and remove the
 * per-user Tailscale auth key. The server starts an embedded tsnet node on
 * save, assigning a 100.x.x.x IP that mobile devices on the same tailnet
 * can connect to.
 *
 * Save runs PUT /api/me/tailscale-key; delete runs DELETE. After each
 * mutation the screen refetches /api/me so the `tailscale_key_set` flag and
 * `tailscale_ips` on the auth-store user stay in sync.
 */
import { useState } from "react";
import { Alert, ScrollView, View } from "react-native";
import { Ionicons } from "@expo/vector-icons";
import { Text } from "@/components/ui/text";
import { Button } from "@/components/ui/button";
import { TextField } from "@/components/ui/text-field";
import { Separator } from "@/components/ui/separator";
import { api, ApiError } from "@/data/api";
import { useAuthStore } from "@/data/auth-store";
import { useServerUrlStore } from "@/data/server-url-store";
import { useT } from "@/lib/i18n";
import { THEME } from "@/lib/theme";
import { useColorScheme } from "@/lib/use-color-scheme";

const TAILSCALE_CGNAT_PREFIX = "100.";

export default function TailscaleSettingsScreen() {
  const user = useAuthStore((s) => s.user);
  const setUser = useAuthStore((s) => s.setUser);
  const serverUrl = useServerUrlStore((s) => s.customUrl);
  const setCustomUrl = useServerUrlStore((s) => s.setCustomUrl);
  const { t } = useT("settings");
  const { colorScheme } = useColorScheme();
  const mutedFg = THEME[colorScheme].mutedForeground;

  const [authKey, setAuthKey] = useState("");
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [fetching, setFetching] = useState(false);

  const keySet = !!user?.tailscale_key_set;
  const tailscaleIPs = user?.tailscale_ips ?? [];
  const firstIP = tailscaleIPs[0];
  const dirty = authKey.trim().length > 0;
  const onTailscaleAddress = serverUrl?.startsWith(TAILSCALE_CGNAT_PREFIX) ?? false;

  const refreshUser = async () => {
    try {
      const updated = await api.getMe();
      setUser(updated);
    } catch {
      // The key mutation succeeded; a failed re-read is non-fatal — the
      // flag will correct itself on next app launch.
    }
  };

  const handleSave = async () => {
    if (!dirty) return;
    setSaving(true);
    try {
      await api.putMyTailscaleKey(authKey.trim());
      setAuthKey("");
      await refreshUser();
    } catch (err) {
      Alert.alert(
        t("tailscale.save_failed"),
        err instanceof ApiError
          ? err.message
          : err instanceof Error
            ? err.message
            : t("tailscale.save_failed"),
      );
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = () => {
    Alert.alert(
      t("tailscale.delete_confirm_title"),
      t("tailscale.delete_confirm_message"),
      [
        { text: t("common:actions.cancel"), style: "cancel" },
        {
          text: t("tailscale.delete"),
          style: "destructive",
          onPress: async () => {
            setDeleting(true);
            try {
              await api.deleteMyTailscaleKey();
              await refreshUser();
            } catch (err) {
              Alert.alert(
                t("tailscale.delete_failed"),
                err instanceof ApiError
                  ? err.message
                  : err instanceof Error
                    ? err.message
                    : t("tailscale.delete_failed"),
              );
            } finally {
              setDeleting(false);
            }
          },
        },
      ],
    );
  };

  const handleFetchKey = async () => {
    setFetching(true);
    try {
      const res = await api.getMyTailscaleKey();
      setAuthKey(res.auth_key);
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) {
        // No key configured — nothing to prefill.
        return;
      }
      Alert.alert(
        t("tailscale.save_failed"),
        err instanceof ApiError
          ? err.message
          : err instanceof Error
            ? err.message
            : t("tailscale.save_failed"),
      );
    } finally {
      setFetching(false);
    }
  };

  return (
    <ScrollView
      className="flex-1 bg-background"
      contentContainerClassName="px-4 py-6 gap-6"
      keyboardShouldPersistTaps="handled"
    >
      <View className="gap-2">
        <View className="flex-row items-center gap-2">
          <Ionicons name="shield-checkmark-outline" size={20} color={mutedFg} />
          <Text className="text-base font-medium text-foreground">
            {t("tailscale.title")}
          </Text>
          {keySet ? (
            <View className="rounded-full bg-emerald-500/15 px-2 py-0.5">
              <Text className="text-xs font-medium text-emerald-600">
                {t("tailscale.configured")}
              </Text>
            </View>
          ) : null}
        </View>
        <Text className="text-sm text-muted-foreground">
          {t("tailscale.help")}
        </Text>
      </View>

      <Separator />

      <View className="gap-4">
        <View>
          <Text className="text-xs text-muted-foreground mb-1.5">
            {t("tailscale.auth_key")}
          </Text>
          <TextField
            value={authKey}
            onChangeText={setAuthKey}
            placeholder={t("tailscale.auth_key_placeholder")}
            autoCapitalize="none"
            autoCorrect={false}
            secureTextEntry
            returnKeyType="done"
          />
        </View>

        {keySet ? (
          <Button
            variant="secondary"
            onPress={handleFetchKey}
            disabled={fetching || saving}
          >
            <Text>
              {fetching ? t("common:states.loading") : t("tailscale.fetch_key")}
            </Text>
          </Button>
        ) : null}
      </View>

      <View className="gap-3">
        <Button onPress={handleSave} disabled={!dirty || saving}>
          <Text>{saving ? t("common:states.loading") : t("tailscale.save")}</Text>
        </Button>

        {keySet ? (
          <Button
            variant="destructive"
            onPress={handleDelete}
            disabled={deleting}
          >
            <Text>{deleting ? t("common:states.loading") : t("tailscale.delete")}</Text>
          </Button>
        ) : null}
      </View>

      {keySet ? (
        <>
          <Separator />
          <View className="gap-3">
            <View className="gap-1">
              <Text className="text-sm font-medium text-foreground">
                {t("tailscale.assigned_ip")}
              </Text>
              {firstIP ? (
                <Text className="text-sm text-emerald-600 font-mono">
                  {tailscaleIPs.join(", ")}
                </Text>
              ) : (
                <Text className="text-xs text-muted-foreground">
                  {t("tailscale.no_ip")}
                </Text>
              )}
            </View>
          </View>
        </>
      ) : null}

      {keySet && !onTailscaleAddress ? (
        <>
          <Separator />
          <View className="gap-3">
            <View className="gap-1">
              <Text className="text-sm font-medium text-foreground">
                {t("tailscale.switch_to_tailscale")}
              </Text>
              <Text className="text-xs text-muted-foreground">
                {t("tailscale.switch_to_tailscale_message")}
              </Text>
            </View>
            {firstIP ? (
              <Button
                variant="secondary"
                onPress={() => setCustomUrl(`http://${firstIP}:8080`)}
              >
                <Text>{t("tailscale.use_assigned_ip", { ip: firstIP })}</Text>
              </Button>
            ) : null}
            <Button
              variant="secondary"
              onPress={() => {
                Alert.alert(
                  t("tailscale.switch_to_tailscale"),
                  t("tailscale.switch_to_tailscale_message"),
                  [
                    { text: t("common:actions.cancel"), style: "cancel" },
                    {
                      text: t("common:actions.confirm"),
                      onPress: () => {
                        Alert.prompt(
                          t("tailscale.switch_to_tailscale"),
                          "http://100.x.x.x:port",
                          (text) => {
                            if (text) setCustomUrl(text);
                          },
                        );
                      },
                    },
                  ],
                );
              }}
            >
              <Text>{t("tailscale.switch_to_tailscale")}</Text>
            </Button>
          </View>
        </>
      ) : null}
    </ScrollView>
  );
}
