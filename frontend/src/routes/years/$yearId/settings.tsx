import { createFileRoute } from '@tanstack/react-router';
import { SettingsPage } from '@/features/year/SettingsPage';

export const Route = createFileRoute('/years/$yearId/settings')({
  component: SettingsPage,
});
