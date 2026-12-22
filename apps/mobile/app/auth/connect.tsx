import { useEffect, useRef, useState } from "react";
import { ActivityIndicator, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { router, useLocalSearchParams } from "expo-router";
import * as Haptics from "expo-haptics";
import { Button } from "@/components/ui/button";
import { Text } from "@/components/ui/text";
import { MulticaLogo } from "@/components/brand/multica-logo";
import { ApiError } from "@/data/api";
import { useAuthStore } from "@/data/auth-store";
import { normalizeServerUrl } from "@/data/server-url-store";
import { useT } from "@/lib/i18n";
import { enterApp } from "@/lib/enter-app";

function firstParam(value: string | string[] | undefined): string {
  if (Array.isArray(value)) return value[0] ?? "";
  return value ?? "";
}

/**
 * Handles deep links of the form:
 *   multica://auth/connect?api=<url>&code=<oneTimeCode>[&ws=<workspaceSlug>]
 * Triggered when scanning the QR code from the iOS System Camera app.
 */
export default function ConnectByDeepLink() {
  const { t } = useT("auth");
  const params = useLocalSearchParams<{
    api?: string | string[];
    code?: string | string[];
    ws?: string | string[];
  }>();
  const connectWithQR = useAuthStore((s) => s.connectWithQR);
  const currentUser = useAuthStore((s) => s.user);
  const startedRef = useRef(false);

  const rawApi = firstParam(params.api);
  const code = firstParam(params.code).trim();
  const ws = firstParam(params.ws).trim() || null;
  const apiUrl = normalizeServerUrl(rawApi);
  const missingParams = !apiUrl || !code;

  const [error, setError] = useState<string | null>(null);
  const displayError = missingParams ? t("qr.invalid_qr") : error;

  useEffect(() => {
    if (missingParams || startedRef.current) return;
    startedRef.current = true;

    void (async () => {
      try {
        const { targetSlug } = await connectWithQR({
          apiUrl,
          code,
          workspaceSlug: ws,
        });
        void Haptics.notificationAsync(Haptics.NotificationFeedbackType.Success);
        enterApp(targetSlug ? `/${targetSlug}/inbox` : "/select-workspace");
      } catch (err) {
        void Haptics.notificationAsync(Haptics.NotificationFeedbackType.Error);
        if (err instanceof ApiError && err.status === 401) {
          setError(t("qr.expired_or_invalid"));
        } else if (err instanceof ApiError && err.status === 0) {
          setError(t("qr.network_failed"));
        } else if (err instanceof Error && err.message) {
          setError(err.message);
        } else {
          setError(t("qr.connect_failed"));
        }
      }
    })();
  }, [apiUrl, code, connectWithQR, missingParams, t, ws]);

  return (
    <SafeAreaView className="flex-1 bg-background">
      <View className="flex-1 items-center justify-center px-6 gap-5">
        <MulticaLogo size={32} />
        {displayError ? (
          <>
            <View className="items-center gap-1.5">
              <Text className="text-xl font-semibold text-foreground text-center">
                {t("qr.error_title")}
              </Text>
              <Text className="text-sm text-destructive text-center">
                {displayError}
              </Text>
              {apiUrl ? (
                <Text className="text-xs text-muted-foreground text-center mt-1">
                  {apiUrl}
                </Text>
              ) : null}
            </View>
            <View className="w-full gap-2.5 mt-2">
              <Button size="lg" onPress={() => router.replace("/auth/scan")}>
                <Text>{t("qr.scan_again")}</Text>
              </Button>
              <Button
                size="lg"
                variant="outline"
                onPress={() => router.replace(currentUser ? "/" : "/login")}
              >
                <Text>{t("qr.back")}</Text>
              </Button>
            </View>
          </>
        ) : (
          <>
            <ActivityIndicator size="large" />
            <View className="items-center gap-1">
              <Text className="text-lg font-semibold text-foreground">
                {t("qr.connecting_title")}
              </Text>
              {apiUrl ? (
                <Text className="text-sm text-muted-foreground text-center">
                  {apiUrl}
                </Text>
              ) : null}
            </View>
          </>
        )}
      </View>
    </SafeAreaView>
  );
}
