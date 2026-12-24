import { IconChartBar, IconDevices, IconHelpCircle, IconLayoutDashboard, IconPackage, IconPuzzle, IconSchool, IconSettings, IconShieldCheck, IconUsers } from '@tabler/icons-react';
import { Stack } from '@mantine/core';
import { tk } from '../i18n';
import * as E from '../entities';
import { AddDevice } from '../pages/AddDevice';
import { Agents } from '../pages/Agents';
import { NotificationSettings } from '../pages/Notifications';
import { ActivityReport, LearningReport, PolicyReport, UsageReport } from '../pages/Reports';
import { LocationReport } from '../pages/LocationReport';
import { Requests } from '../pages/Requests';
import { AuditLog } from '../pages/AuditLog';
import { CustomGames } from '../pages/CustomGames';
import { GamesTab } from '../pages/GamePlay';
import { Dashboard } from '../pages/Dashboard';
import { PolicyImport } from '../pages/PolicyImport';
import { ReconnectCard } from '../pages/ReconnectCard';
import { SignInSettings } from '../pages/SignIn';
import { BrandingSettings } from '../pages/BrandingSettings';
import { ServerSettings } from '../pages/ServerSettings';
import { SoftwareTab } from '../pages/Software';
import { UpdateSettings } from '../pages/Updates';
import { UsersTab } from '../pages/UsersTab';
import type { TreeGroup, TreeTab } from './types';

const tab = (id: string, labelKey: string, perm?: string, render?: TreeTab['render']): TreeTab => ({ id, labelKey, perm, render });
const osTab = (os: string) => tab(os, tk(`os.${os}`), undefined, () => <E.device.Tab query={{ os }} extra={<Stack gap="xs">{(os === 'android' || os === 'ios' || os === 'windows') && <div><AddDevice os={os} /></div>}<ReconnectCard os={os} /></Stack>} />);

/** Sidebar > Page > Tab. */
export const appTree: TreeGroup[] = [
  {
    id: 'main',
    pages: [
      { id: 'dashboard', labelKey: tk('nav.dashboard'), icon: IconLayoutDashboard, render: Dashboard },
      {
        id: 'children',
        labelKey: tk('nav.children'),
        icon: IconUsers,
        perm: 'children.view',
        tabs: [tab('children', tk('tabs.children'), undefined, () => <E.child.Tab />), tab('chores', tk('tabs.chores'), 'chores.manage', () => <E.chore.Tab />), tab('requests', tk('tabs.requests'), 'requests.decide', Requests)],
      },
      {
        id: 'devices',
        labelKey: tk('nav.devices'),
        icon: IconDevices,
        perm: 'devices.view',
        tabs: [osTab('android'), osTab('windows'), osTab('macos'), osTab('ios')],
      },
      {
        id: 'software',
        labelKey: tk('nav.software'),
        icon: IconPackage,
        perm: 'devices.install',
        tabs: ['android', 'windows', 'macos', 'ios'].map((os) => tab(os, tk(`os.${os}`), undefined, () => <SoftwareTab key={os} os={os} />)),
      },
    ],
  },
  {
    id: 'rules',
    labelKey: tk('nav.rules'),
    pages: [
      {
        id: 'policies',
        labelKey: tk('nav.policies'),
        icon: IconShieldCheck,
        perm: 'policies.view',
        tabs: [tab('child', tk('tabs.childPolicies'), undefined, () => <E.policy.Tab query={{ kind: 'child' }} extra={<PolicyImport />} />),
          tab('device', tk('tabs.devicePolicies'), undefined, () => <E.policy.Tab query={{ kind: 'device' }} filter={(r) => !r.isDefault} extra={<PolicyImport />} />),
          tab('defaults', tk('tabs.defaults'), undefined, () => <E.policy.Tab query={{ kind: 'device' }} filter={(r) => !!r.isDefault} fixed />),],
      },
      {
        id: 'groups',
        labelKey: tk('nav.groups'),
        icon: IconPuzzle,
        perm: 'policies.view',
        tabs: [
          tab('software', tk('tabs.software'), undefined, () => <E.softwareGroup.Tab />),
          tab('hardware', tk('tabs.hardware'), undefined, () => <E.hardwareGroup.Tab />),
          tab('wifi', tk('tabs.wifi'), undefined, () => <E.wifiGroup.Tab />),
          tab('domains', tk('tabs.domains'), undefined, () => <E.domainGroup.Tab />),
          tab('phones', tk('tabs.phones'), undefined, () => <E.phoneGroup.Tab />),
          tab('schedules', tk('tabs.schedules'), undefined, () => <E.schedule.Tab />),
          tab('holidays', tk('tabs.holidays'), undefined, () => <E.holiday.Tab />),
          tab('places', tk('tabs.places'), undefined, () => <E.place.Tab />),
        ],
      },
      {
        id: 'learning',
        labelKey: tk('nav.learning'),
        icon: IconSchool,
        perm: 'learning.edit',
        tabs: [tab('games', tk('tabs.games'), undefined, GamesTab), tab('customGames', tk('tabs.customGames'), undefined, CustomGames), tab('gameGroups', tk('tabs.gameGroups'), undefined, () => <E.gameGroup.Tab />), tab('earning', tk('tabs.earning'), undefined, () => <E.earning.Tab />)],
      },
    ],
  },
  {
    id: 'insight',
    pages: [
      {
        id: 'reports',
        labelKey: tk('nav.reports'),
        icon: IconChartBar,
        perm: 'reports.view',
        tabs: [tab('usage', tk('tabs.usage'), undefined, UsageReport), tab('activity', tk('tabs.activity'), undefined, ActivityReport), tab('learning', tk('tabs.learningReport'), undefined, LearningReport),
          tab('policy', tk('tabs.policyReport'), 'policies.view', PolicyReport), tab('location', tk('tabs.location'), undefined, LocationReport)],
      },
      {
        id: 'settings',
        labelKey: tk('nav.settings'),
        icon: IconSettings,
        tabs: [
          tab('server', tk('tabs.server'), 'settings.server', ServerSettings),
          tab('branding', tk('tabs.branding'), 'settings.server', BrandingSettings),
          tab('updates', tk('tabs.updates'), 'admin', UpdateSettings),
          tab('users', tk('tabs.users'), 'users.manage', UsersTab),
          tab('sign-in', tk('tabs.signIn'), 'admin', SignInSettings),
          tab('notifications', tk('tabs.notifications'), undefined, NotificationSettings),
          tab('agents', tk('tabs.agents'), 'agents.manage', Agents),
          tab('audit', tk('tabs.audit'), 'audit.view', AuditLog),
        ],
      },
      // The router shows the documents (help/HelpPage).
      { id: 'help', labelKey: tk('nav.help'), icon: IconHelpCircle },
    ],
  },
];

export const allPages = appTree.flatMap((g) => g.pages);
export const pageById = (id: string) => allPages.find((p) => p.id === id);
