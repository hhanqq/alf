import type {Meta, StoryObj} from '@storybook/react-vite';
import {LiveCollectionStatus} from '../components/LiveCollectionStatus';

const meta = {
    id: 'project-runtime-modes',
    title: 'Проектные компоненты/Живой сбор',
    component: LiveCollectionStatus,
    parameters: {layout: 'padded'},
} satisfies Meta<typeof LiveCollectionStatus>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Choices: Story = {name: 'Статус в настройках меню'};
