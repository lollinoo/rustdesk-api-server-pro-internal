<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { $t } from '@/locales';
import { useNaiveForm } from '@/hooks/common/form';
import { addUser, editUser, getTOTP } from '@/service/api/user_management';
import { UserLoginVerifyOptions, UserStatusOptions, translateOptions } from '@/constants/business';

defineOptions({
  name: 'UserEdit'
});

interface Props {
  /** the type of operation */
  operateType: NaiveUI.TableOperateType;
  /** the edit row data */
  rowData?: Api.UserManagement.User | null;
}

const props = defineProps<Props>();

interface Emits {
  (e: 'submitted'): void;
}

const emit = defineEmits<Emits>();

const visible = defineModel<boolean>('visible', {
  default: false
});

const { formRef, validate, restoreValidation } = useNaiveForm();

const title = computed(() => {
  const titles: Record<NaiveUI.TableOperateType, string> = {
    add: $t('page.user.list.addUser'),
    edit: $t('page.user.list.editUser')
  };
  return titles[props.operateType];
});

type Model = Api.UserManagement.UserForm;

const model: Model = reactive(createDefaultModel());

function createDefaultModel(): Model {
  return {
    id: 0,
    username: '',
    password: '',
    name: '',
    email: '',
    licensed_devices: 0,
    login_verify: 'access_token',
    tfa_secret: '',
    note: '',
    status: 1,
    is_admin: false,
    admin_status: 0,
    tfa_code: ''
  };
}

type RuleKey = Extract<
  keyof Model,
  'username' | 'password' | 'name' | 'email' | 'login_verify' | 'tfa_secret' | 'tfa_code' | 'status'
>;

const rules: Record<RuleKey, App.Global.FormRule> = {
  username: {
    required: true,
    message: $t('page.user.list.inputUsername')
  },
  password: {
    required: true,
    message: $t('page.user.list.inputPassword')
  },
  name: {
    required: true,
    message: $t('page.user.list.inputNickname')
  },
  email: {
    pattern: /^\w+([-+.]\w+)*@\w+([-.]\w+)*\.\w+([-.]\w+)*$/,
    message: $t('page.user.list.emailFormatError'),
    trigger: 'blur'
  },
  login_verify: {
    required: true,
    message: $t('page.user.list.selectUserStatus')
  },
  tfa_secret: {
    required: false,
    message: $t('page.user.list.require2FASecret')
  },
  tfa_code: {
    required: false,
    message: $t('page.user.list.require2FACode')
  },
  status: {
    required: true,
    message: $t('page.user.list.selectUserStatus')
  }
};

function handleInitModel() {
  clearEnrollment();
  rules.password.required = props.operateType === 'add';
  Object.assign(model, createDefaultModel());

  if (props.operateType === 'edit' && props.rowData) {
    Object.assign(model, props.rowData);
  }
}

function closeDrawer() {
  visible.value = false;
}

async function handleSubmit() {
  await validate();
  const method = props.operateType === 'add' ? addUser : editUser;
  const res = await method(model);

  if (res?.error === null) {
    const k = `api.${res.message}` as App.I18n.I18nKey;
    window.$message?.success($t(k));
    closeDrawer();
    emit('submitted');
  }
}

const tfaUrl = ref('');
let enrollmentRequest = 0;

function clearEnrollment() {
  enrollmentRequest += 1;
  tfaUrl.value = '';
  model.tfa_secret = '';
  model.tfa_code = '';
  rules.tfa_secret.required = false;
  rules.tfa_code.required = false;
}

async function handleLoginVerifyChanged(value: string) {
  clearEnrollment();
  if (value !== 'tfa_check') return;
  if (!model.username) {
    window.$message?.error($t('page.user.list.inputUsername'));
    return;
  }
  const generation = enrollmentRequest;
  const { data } = await getTOTP(model.username);
  if (!data || generation !== enrollmentRequest || !visible.value) return;
  tfaUrl.value = data.url;
  model.tfa_secret = data.key;
  rules.tfa_secret.required = true;
  rules.tfa_code.required = true;
}

watch(() => model.username, clearEnrollment, { flush: 'sync' });
watch(
  [visible, () => props.rowData?.id, () => props.operateType],
  () => {
    handleInitModel();
    if (visible.value) restoreValidation();
  },
  { flush: 'sync' }
);
</script>

<template>
  <NDrawer v-model:show="visible" display-directive="show" :width="360">
    <NDrawerContent :title="title" :native-scrollbar="false" closable>
      <NForm ref="formRef" :model="model" :rules="rules">
        <NFormItem :label="$t('dataMap.user.username')" path="username">
          <NInput
            v-model:value="model.username"
            :disabled="operateType === 'edit'"
            :placeholder="$t('page.user.list.inputUsername')"
          />
        </NFormItem>
        <NFormItem :label="$t('dataMap.user.password')" path="password">
          <NInput
            v-model:value="model.password"
            type="password"
            :input-props="{ autocomplete: 'new-password' }"
            show-password-on="click"
            :placeholder="$t('page.user.list.inputPassword')"
          />
        </NFormItem>
        <NFormItem :label="$t('dataMap.user.name')" path="name">
          <NInput v-model:value="model.name" :placeholder="$t('page.user.list.inputNickname')" />
        </NFormItem>
        <NFormItem :label="$t('dataMap.user.email')" path="email">
          <NInput v-model:value="model.email" />
        </NFormItem>
        <NFormItem :label="$t('dataMap.user.note')" path="note">
          <NInput v-model:value="model.note" />
        </NFormItem>
        <NFormItem :label="$t('dataMap.user.licensed_devices')" path="licensed_devices">
          <NInputNumber v-model:value="model.licensed_devices" />
        </NFormItem>
        <NFormItem
          v-if="!(operateType === 'edit' && model.is_admin)"
          :label="$t('dataMap.user.is_admin')"
          path="is_admin"
        >
          <NSwitch v-model:value="model.is_admin">
            <template #checked>{{ $t('common.yesOrNo.yes') }}</template>
            <template #unchecked>{{ $t('common.yesOrNo.no') }}</template>
          </NSwitch>
        </NFormItem>
        <NFormItem :label="$t('dataMap.user.login_verify')" path="login_verify">
          <NSelect
            v-model:value="model.login_verify"
            :options="translateOptions(UserLoginVerifyOptions)"
            @update-value="handleLoginVerifyChanged"
          />
        </NFormItem>
        <NFormItem
          v-if="model.login_verify === 'tfa_check'"
          :label="$t('page.user.list.tfa_secret_bind')"
          path="tfa_secret"
        >
          <NSpace vertical>
            <NButton @click="() => handleLoginVerifyChanged('tfa_check')">
              {{ $t('page.user.list.tfa_secret_bind') }}
            </NButton>
            <NQrCode v-if="tfaUrl" :value="tfaUrl" :size="220" />
          </NSpace>
        </NFormItem>
        <NFormItem v-if="model.tfa_secret" :label="$t('dataMap.user.tfa_secret')" path="tfa_secret">
          <NInput v-model:value="model.tfa_secret" type="textarea" readonly="true" />
        </NFormItem>
        <NFormItem v-if="model.tfa_secret" :label="$t('dataMap.user.tfa_code')" path="tfa_code">
          <NInput v-model:value="model.tfa_code" />
        </NFormItem>
        <NFormItem v-if="!(operateType === 'edit' && model.is_admin)" :label="$t('dataMap.user.status')" path="status">
          <NSelect v-model:value="model.status" :options="translateOptions(UserStatusOptions)" />
        </NFormItem>
      </NForm>
      <template #footer>
        <NSpace :size="16">
          <NButton @click="closeDrawer">{{ $t('common.cancel') }}</NButton>
          <NButton type="primary" @click="handleSubmit">{{ $t('common.confirm') }}</NButton>
        </NSpace>
      </template>
    </NDrawerContent>
  </NDrawer>
</template>

<style scoped></style>
