import { IconChartBar, IconDevices, IconLayoutDashboard, IconPuzzle, IconSchool, IconSettings, IconShieldCheck, IconUsers } from '@tabler/icons-react';
import { tk } from '../i18n';
import { Placeholder } from './Placeholder';
import type { TreeGroup, TreeTab } from './types';

const tab = (id: string, labelKey: string, perm?: string): TreeTab => ({ id, labelKey, perm, render: Placeholder });

/** Sidebar > Page > Tab. Entity pages replace the placeholders in phases 7 to 9. */
export const appTree: TreeGroup[] = [
  {
    id: 'main',
    pages: [
      { id: 'dashboard', labelKey: tk('nav.dashboard'), icon: IconLayoutDashboard, render: Placeholder },
      {
        id: 'children',
        labelKey: tk('nav.children'),
        icon: IconUsers,
        perm: 'children.view',
        tabs: [tab('children', tk('tabs.children')), tab('chores', tk('tabs.chores'), 'chores.manage'), tab('requests', tk('tabs.requests'), 'requests.decide')],
      },
      {
        id: 'devices',
        labelKey: tk('nav.devices'),
        icon: IconDevices,
        perm: 'devices.view',
        tabs: [tab('android', tk('os.android')), tab('windows', tk('os.windows')), tab('macos', tk('os.macos')), tab('ios', tk('os.ios'))],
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
        tabs: [tab('child', tk('tabs.childPolicies')), tab('device', tk('tabs.devicePolicies')), tab('defaults', tk('tabs.defaults'))],
      },
      {
        id: 'groups',
        labelKey: tk('nav.groups'),
        icon: IconPuzzle,
        perm: 'policies.view',
        tabs: [
          tab('software', tk('tabs.software')),
          tab('hardware', tk('tabs.hardware')),
          tab('wifi', tk('tabs.wifi')),
          tab('domains', tk('tabs.domains')),
          tab('phones', tk('tabs.phones')),
          tab('schedules', tk('tabs.schedules')),
          tab('holidays', tk('tabs.holidays')),
          tab('places', tk('tabs.places')),
        ],
      },
      {
        id: 'learning',
        labelKey: tk('nav.learning'),
        icon: IconSchool,
        perm: 'learning.edit',
        tabs: [tab('games', tk('tabs.games')), tab('gameGroups', tk('tabs.gameGroups')), tab('earning', tk('tabs.earning'))],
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
        tabs: [tab('usage', tk('tabs.usage')), tab('activity', tk('tabs.activity')), tab('learning', tk('tabs.learningReport')), tab('policy', tk('tabs.policyReport'))],
      },
      {
        id: 'settings',
        labelKey: tk('nav.settings'),
        icon: IconSettings,
        tabs: [
          tab('server', tk('tabs.server'), 'settings.server'),
          tab('users', tk('tabs.users'), 'users.manage'),
          tab('notifications', tk('tabs.notifications')),
          tab('agents', tk('tabs.agents'), 'agents.manage'),
          tab('audit', tk('tabs.audit'), 'audit.view'),
        ],
      },
    ],
  },
];

export const allPages = appTree.flatMap((g) => g.pages);
export const pageById = (id: string) => allPages.find((p) => p.id === id);
