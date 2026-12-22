import { useEffect, useRef, useState } from "react";
import { ActivityIndicator, Linking, Pressable, StyleSheet, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { router } from "expo-router";
import { CameraView, useCameraPermissions, type BarcodeScanningResult } from "expo-camera";
import * as Haptics from "expo-haptics";
import { Ionicons } from "@expo/vector-icons";
import { Button } from "@/components/ui/button";
import { Text } from "@/components/ui/text";
import { ApiError } from "@/data/api";
import { useAuthStore } from "@/data/auth-store";
import { parseConnectQRPayload } from "@/lib/qr-connect";
import { useT } from "@/lib/i18n";
import { enterApp } from "@/lib/enter-app";

export default function ScanConnectQR() {
  const { t } = useT("auth");
  const connectWithQR = useAuthStore((s) => s.connectWithQR);
  const [permission, requestPermission] = useCameraPermissions();
  const [connecting, setConnecting] = useState(false);
  const [connectingUrl, setConnectingUrl] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const lockRef = useRef(false);
  const unlockTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    if (permission && !permission.granted && permission.canAskAgain) {
      void requestPermission();
    }
  }, [permission, requestPermission]);

  useEffect(() => {
    return () => {
      if (unlockTimerRef.current) clearTimeout(unlockTimerRef.current);
    };
  }, []);

  const scheduleUnlock = () => {
    if (unlockTimerRef.current) clearTimeout(unlockTimerRef.current);
    unlockTimerRef.current = setTimeout(() => {
      lockRef.current = false;
    }, 1500);
  };

  const handleBarcodeScanned = async (result: BarcodeScanningResult) => {
    if (lockRef.current) return;
    lockRef.current = true;

    const parsed = parseConnectQRPayload(result.data ?? "");
    if (!parsed.ok) {
      void Haptics.notificationAsync(Haptics.NotificationFeedbackType.Error);
      setError(
        parsed.reason === "invalid_url" ? t("qr.invalid_url") : t("qr.invalid_qr"),
      );
      scheduleUnlock();
      return;
    }

    void Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Medium);
    setError(null);
    setConnecting(true);
    setConnectingUrl(parsed.apiUrl);

    try {
      const { targetSlug } = await connectWithQR({
        apiUrl: parsed.apiUrl,
        code: parsed.code,
        workspaceSlug: parsed.workspaceSlug,
      });
      void Haptics.notificationAsync(Haptics.NotificationFeedbackType.Success);
      enterApp(targetSlug ? `/${targetSlug}/inbox` : "/select-workspace");
    } catch (err) {
      void Haptics.notificationAsync(Haptics.NotificationFeedbackType.Error);
      setConnecting(false);
      setConnectingUrl(null);
      if (err instanceof ApiError && err.status === 401) {
        setError(t("qr.expired_or_invalid"));
      } else if (err instanceof ApiError && err.status === 0) {
        setError(t("qr.network_failed"));
      } else if (err instanceof Error && err.message) {
        setError(err.message);
      } else {
        setError(t("qr.connect_failed"));
      }
      scheduleUnlock();
    }
  };

  const onClose = () => {
    if (router.canGoBack()) {
      router.back();
    } else {
      router.replace("/login");
    }
  };

  if (!permission) {
    return (
      <SafeAreaView className="flex-1 bg-background items-center justify-center">
        <ActivityIndicator />
      </SafeAreaView>
    );
  }

  if (!permission.granted) {
    return (
      <SafeAreaView className="flex-1 bg-background">
        <View className="flex-row justify-end px-4 pt-2">
          <Pressable
            onPress={onClose}
            hitSlop={12}
            className="h-10 w-10 items-center justify-center rounded-full bg-secondary"
          >
            <Ionicons name="close" size={22} color="#888888" />
          </Pressable>
        </View>
        <View className="flex-1 items-center justify-center px-6 gap-4">
          <Ionicons name="camera-outline" size={44} color="#888888" />
          <View className="items-center gap-1.5">
            <Text className="text-xl font-semibold text-foreground text-center">
              {t("qr.camera_permission_title")}
            </Text>
            <Text className="text-sm text-muted-foreground text-center">
              {t("qr.camera_permission_message")}
            </Text>
          </View>
          <View className="w-full gap-2.5 mt-2">
            {permission.canAskAgain ? (
              <Button size="lg" onPress={() => void requestPermission()}>
                <Text>{t("qr.camera_permission_allow")}</Text>
              </Button>
            ) : (
              <Button size="lg" onPress={() => void Linking.openSettings()}>
                <Text>{t("qr.camera_permission_settings")}</Text>
              </Button>
            )}
            <Button size="lg" variant="outline" onPress={onClose}>
              <Text>{t("qr.back")}</Text>
            </Button>
          </View>
        </View>
      </SafeAreaView>
    );
  }

  return (
    <View className="flex-1 bg-black">
      <CameraView
        style={StyleSheet.absoluteFill}
        facing="back"
        barcodeScannerSettings={{ barcodeTypes: ["qr"] }}
        onBarcodeScanned={connecting ? undefined : handleBarcodeScanned}
      />

      <SafeAreaView className="flex-1 justify-between px-6 py-4">
        <View className="flex-row items-center justify-between">
          <View className="w-10" />
          <Text className="text-base font-semibold text-white">
            {t("qr.scan_title")}
          </Text>
          <Pressable
            onPress={onClose}
            hitSlop={12}
            className="h-10 w-10 items-center justify-center rounded-full bg-black/50"
          >
            <Ionicons name="close" size={22} color="#ffffff" />
          </Pressable>
        </View>

        <View className="items-center justify-center">
          <View className="h-64 w-64 rounded-2xl border-2 border-white/80 bg-transparent" />
          <Text className="mt-5 text-sm text-white/90 text-center px-4">
            {t("qr.scan_hint")}
          </Text>
        </View>

        <View className="min-h-16 items-center justify-center">
          {connecting ? (
            <View className="flex-row items-center gap-2.5 rounded-xl bg-black/75 px-4 py-3">
              <ActivityIndicator color="#ffffff" />
              <View>
                <Text className="text-sm font-medium text-white">
                  {t("qr.connecting_title")}
                </Text>
                {connectingUrl ? (
                  <Text className="text-xs text-white/75">{connectingUrl}</Text>
                ) : null}
              </View>
            </View>
          ) : error ? (
            <View className="rounded-xl bg-destructive/90 px-4 py-2.5">
              <Text className="text-sm text-white text-center">{error}</Text>
            </View>
          ) : null}
        </View>
      </SafeAreaView>
    </View>
  );
}
