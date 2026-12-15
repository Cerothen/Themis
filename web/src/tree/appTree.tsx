import { CallReport, CallRulesEditor } from '../pages/Calls';
import {
  IconApps,
  IconUsersGroup,
  IconChartBar,
  IconDeviceTablet,
  IconDeviceTabletPlus,
  IconLayoutDashboard,
  IconMoodKid,
  IconSettings,
} from '@tabler/icons-react';
import type { AppTree } from './types';
import { DashboardPage } from '../pages/DashboardPage';
import { AllSchedules } from '../pages/rules/ScheduleEditor';
import { DayExceptions } from '../pages/rules/DayExceptions';
import { CapabilityMatrix } from '../pages/CapabilityMatrix';
import { GuardiansTable } from '../pages/GuardiansTable';
import { ActivityLog } from '../pages/ActivityLog';
import { BackupSettings } from '../pages/BackupSettings';
import { AppRelease } from '../pages/AppRelease';
import { LearningReport } from '../pages/LearningReport';
import { PushSettings } from '../pages/PushSettings';
import { UsageReport } from '../pages/UsageReport';
import { WebHistory } from '../pages/WebHistory';
import { DomainReport, DomainRulesEditor, EveryoneNetworkPanel } from '../pages/Dns';
import { EarningEditor } from '../pages/rules/EarningEditor';
import { AppLimitsEditor } from '../pages/rules/AppLimitsEditor';
import { ServerInfo } from '../pages/ServerInfo';
import { AppearanceSettings } from '../pages/AppearanceSettings';
import { comingSoon } from '../pages/ComingSoon';
import { DevicesTable } from '../pages/DevicesTable';
import { ManualCommands, UsbSetup } from '../pages/UsbSetup';
import { AddDevice } from '../pages/AddDevice';
import { ChildrenPage } from '../pages/rules/ChildrenPage';
import { GradesPage } from '../pages/rules/GradesPage';
import { CustomGameChildSettings, CustomGamePackages, CustomGameSessions } from '../pages/rules/CustomGamesPage';
import { AlwaysAllowedEveryone, AlwaysBlockedEveryone, AppGroupsTable } from '../pages/rules/AppGroupsPage';

/**
 * The map of every page, tab, card, section and setting in the web UI.
 * Every option has exactly one place here. See docs/spec/web-ui.md.
 */
export const appTree: AppTree = {
  sidebar: [
    { id: 'dashboard', label: 'Dashboard', icon: IconLayoutDashboard, special: DashboardPage },
    {
      id: 'children',
      label: 'Children',
      description: 'Profiles, schedules, earning and reports for each child.',
      icon: IconMoodKid,
      tabs: [
        {
          id: 'profiles',
          label: 'Profiles',
          cards: [
            {
              id: 'list',
              label: 'Children',
              sections: [
                {
                  id: 'all',
                  label: 'All children',
                  items: [{ kind: 'custom', id: 'children-table', component: ChildrenPage }],
                },
              ],
            },
          ],
        },
        {
          id: 'grades',
          label: 'Grades',
          cards: [
            {
              id: 'games',
              label: 'Earning games per grade',
              sections: [{ id: 'matrix', label: 'Games and grades', items: [{ kind: 'custom', id: 'game-grades', component: GradesPage }] }],
            },
          ],
        },
        {
          id: 'custom-games',
          label: 'Custom games',
          cards: [
            {
              id: 'packages',
              label: 'Game packages',
              sections: [
                { id: 'list', label: 'Uploaded games', items: [{ kind: 'custom', id: 'custom-game-packages', component: CustomGamePackages }] },
              ],
            },
            {
              id: 'per-child',
              label: 'Settings per child',
              sections: [
                {
                  id: 'child',
                  label: 'Weight, pace and game settings',
                  items: [{ kind: 'custom', id: 'custom-game-child', component: CustomGameChildSettings }],
                },
              ],
            },
            {
              id: 'sessions',
              label: 'Sessions and replays',
              sections: [
                { id: 'log', label: 'Played puzzles', items: [{ kind: 'custom', id: 'custom-game-sessions', component: CustomGameSessions }] },
              ],
            },
          ],
        },
        {
          id: 'schedules',
          label: 'Schedules',
          cards: [
            {
              id: 'all-schedules',
              label: 'All schedules',
              sections: [{ id: 'all', label: 'Every schedule', items: [{ kind: 'custom', id: 'all-schedules', component: AllSchedules }] }],
            },
            {
              id: 'holidays',
              label: 'Holidays and exception days',
              sections: [{ id: 'days', label: 'Days', items: [{ kind: 'custom', id: 'day-exceptions', component: DayExceptions }] }],
            },
          ],
        },
      ],
    },
    {
      id: 'devices',
      label: 'Devices',
      description: 'Enrolled tablets, their control tier and what each can do.',
      icon: IconDeviceTablet,
      tabs: [
        {
          id: 'list',
          label: 'Devices',
          cards: [
            {
              id: 'enrolled',
              label: 'Enrolled devices',
              sections: [
                {
                  id: 'all',
                  label: 'All devices',
                  items: [{ kind: 'custom', id: 'devices-table', component: DevicesTable }],
                },
              ],
            },
          ],
        },
        {
          id: 'capabilities',
          label: 'Capability matrix',
          cards: [
            {
              id: 'matrix',
              label: 'What each feature needs',
              description: 'Lowest control tier and Android version for each mechanism, plus planned iOS, Windows and macOS support.',
              sections: [{ id: 'features', label: 'Features', items: [{ kind: 'custom', id: 'matrix', component: CapabilityMatrix }] }],
            },
          ],
        },
      ],
    },
    {
      id: 'everyone',
      label: 'Everyone',
      description: "Settings for every child and every tablet. A child's or tablet's own settings replace these; lists add together.",
      icon: IconUsersGroup,
      tabs: [
        {
          id: 'apps',
          label: 'Apps',
          cards: [
            {
              id: 'always-allowed',
              label: 'Always allowed',
              sections: [
                { id: 'everyone', label: 'For every child', items: [{ kind: 'custom', id: 'always-allowed', component: AlwaysAllowedEveryone }] },
              ],
            },
            {
              id: 'always-blocked',
              label: 'Always blocked',
              sections: [
                { id: 'everyone', label: 'For every child', items: [{ kind: 'custom', id: 'always-blocked', component: AlwaysBlockedEveryone }] },
              ],
            },
            {
              id: 'app-limits',
              label: 'Daily app limits',
              sections: [
                { id: 'everyone', label: 'For every child', items: [{ kind: 'custom', id: 'app-limits', component: () => <AppLimitsEditor /> }] },
              ],
            },
          ],
        },
        {
          id: 'websites',
          label: 'Websites',
          cards: [
            {
              id: 'domains',
              label: 'Websites (DNS filter)',
              sections: [
                { id: 'everyone', label: 'For every child', items: [{ kind: 'custom', id: 'domain-rules', component: () => <DomainRulesEditor /> }] },
              ],
            },
          ],
        },
        {
          id: 'earning',
          label: 'Earning',
          cards: [
            {
              id: 'earning',
              label: 'Earning time',
              sections: [
                {
                  id: 'everyone',
                  label: 'Every child without their own settings',
                  items: [{ kind: 'custom', id: 'earning', component: () => <EarningEditor /> }],
                },
              ],
            },
          ],
        },
        {
          id: 'calls',
          label: 'Calls',
          cards: [
            {
              id: 'calls',
              label: 'Who can call and be called',
              sections: [
                {
                  id: 'everyone',
                  label: 'Every child without their own settings',
                  items: [{ kind: 'custom', id: 'calls', component: () => <CallRulesEditor /> }],
                },
              ],
            },
          ],
        },
        {
          id: 'network',
          label: 'Network',
          cards: [
            {
              id: 'network',
              label: 'DNS filter',
              sections: [
                {
                  id: 'everyone',
                  label: 'Every tablet without its own settings',
                  items: [{ kind: 'custom', id: 'network', component: EveryoneNetworkPanel }],
                },
              ],
            },
          ],
        },
      ],
    },
    {
      id: 'app-groups',
      label: 'App groups',
      icon: IconApps,
      tabs: [
        {
          id: 'groups',
          label: 'Groups',
          cards: [
            {
              id: 'groups',
              label: 'App groups',
              sections: [{ id: 'all', label: 'Groups', items: [{ kind: 'custom', id: 'groups', component: AppGroupsTable }] }],
            },
          ],
        },
      ],
    },
    {
      id: 'reports',
      label: 'Reports',
      icon: IconChartBar,
      tabs: [
        {
          id: 'usage',
          label: 'Usage',
          cards: [
            {
              id: 'usage',
              label: 'Screen time',
              sections: [{ id: 'usage', label: 'Usage', items: [{ kind: 'custom', id: 'usage', component: UsageReport }] }],
            },
          ],
        },
        {
          id: 'web',
          label: 'Web history',
          cards: [
            {
              id: 'web',
              label: 'Web history',
              sections: [{ id: 'web', label: 'Sites and pages', items: [{ kind: 'custom', id: 'web', component: WebHistory }] }],
            },
          ],
        },
        {
          id: 'domains',
          label: 'Domains',
          cards: [
            {
              id: 'domains',
              label: 'Domains looked up',
              description: 'From tablets with the DNS filter on. Kept for 30 days.',
              sections: [{ id: 'domains', label: 'Domains', items: [{ kind: 'custom', id: 'domain-report', component: DomainReport }] }],
            },
          ],
        },
        {
          id: 'calls',
          label: 'Calls',
          cards: [
            {
              id: 'calls',
              label: 'Calls made and received',
              description: 'From phones and tablets with a SIM. Kept for 30 days.',
              sections: [{ id: 'calls', label: 'Calls', items: [{ kind: 'custom', id: 'call-report', component: CallReport }] }],
            },
          ],
        },
        {
          id: 'learning',
          label: 'Learning',
          cards: [
            {
              id: 'learning',
              label: 'Earning questions',
              description: 'How each child does on the questions they answer to earn time. Kept for 30 days.',
              sections: [
                { id: 'learning', label: 'By question type', items: [{ kind: 'custom', id: 'learning-report', component: LearningReport }] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: 'add-device',
      label: 'Add a device',
      icon: IconDeviceTabletPlus,
      role: 'approver',
      tabs: [
        {
          id: 'start',
          label: 'Get started',
          cards: [
            {
              id: 'enroll',
              label: 'Enroll a device',
              sections: [{ id: 'qr', label: 'Enrollment code', items: [{ kind: 'custom', id: 'qr', component: AddDevice }] }],
            },
            {
              id: 'usb',
              label: 'Full control over USB',
              sections: [
                { id: 'wizard', label: 'USB setup (Chrome or Edge)', items: [{ kind: 'custom', id: 'wizard', component: UsbSetup }] },
                { id: 'manual', label: 'Or run the commands yourself', items: [{ kind: 'custom', id: 'manual', component: ManualCommands }] },
              ],
            },
            {
              id: 'download',
              label: 'Download the app',
              sections: [
                {
                  id: 'apk',
                  label: 'App',
                  items: [
                    {
                      kind: 'custom',
                      id: 'apk',
                      component: comingSoon('Preconfigured APK downloads and the setup guides arrive with the Android app (step 3).'),
                    },
                  ],
                },
              ],
            },
          ],
        },
      ],
    },
    {
      id: 'settings',
      label: 'Settings',
      icon: IconSettings,
      tabs: [
        {
          id: 'server',
          label: 'Server',
          cards: [
            {
              id: 'about',
              label: 'About this server',
              sections: [{ id: 'version', label: 'Version and TLS', items: [{ kind: 'custom', id: 'server-info', component: ServerInfo }] }],
            },
            {
              id: 'app-release',
              label: 'Tablet app',
              description: 'The release tablets are set up with and update to.',
              sections: [
                { id: 'release', label: 'Current release', items: [{ kind: 'custom', id: 'app-release', component: AppRelease, role: 'admin' }] },
              ],
            },
            {
              id: 'backup',
              label: 'Backup and restore',
              sections: [{ id: 'backup', label: 'Backup', items: [{ kind: 'custom', id: 'backup', component: BackupSettings, role: 'admin' }] }],
            },
          ],
        },
        {
          id: 'accounts',
          label: 'Accounts',
          role: 'admin',
          cards: [
            {
              id: 'guardians',
              label: 'Parents and admins',
              description: 'Who can sign in and what they can do. People who sign in with single sign-on appear here after their first login.',
              sections: [{ id: 'list', label: 'Accounts', items: [{ kind: 'custom', id: 'guardians', component: GuardiansTable }] }],
            },
          ],
        },
        {
          id: 'activity',
          label: 'Activity log',
          role: 'admin',
          cards: [
            {
              id: 'audit',
              label: 'Activity log',
              description: 'Every change parents and admins made, and alerts tablets raised. Kept for a year.',
              sections: [{ id: 'log', label: 'Newest first', items: [{ kind: 'custom', id: 'audit', component: ActivityLog }] }],
            },
          ],
        },
        {
          id: 'notifications',
          label: 'Notifications',
          cards: [
            {
              id: 'push',
              label: 'Notifications',
              sections: [{ id: 'push', label: 'This browser', items: [{ kind: 'custom', id: 'push', component: PushSettings }] }],
            },
          ],
        },
        {
          id: 'appearance',
          label: 'Appearance',
          cards: [
            {
              id: 'theme',
              label: 'Theme',
              sections: [{ id: 'colors', label: 'Colours', items: [{ kind: 'custom', id: 'scheme', component: AppearanceSettings }] }],
            },
          ],
        },
      ],
    },
  ],
  unstructured: [],
};
