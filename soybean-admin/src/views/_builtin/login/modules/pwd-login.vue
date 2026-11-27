<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import { $t } from '@/locales';
import { useNaiveForm } from '@/hooks/common/form';
import { useAuthStore } from '@/store/modules/auth';
import { fetchCaptcha } from '@/service/api/auth';

defineOptions({
  name: 'PwdLogin'
});

const authStore = useAuthStore();
const { formRef, validate } = useNaiveForm();

const model: Api.Form.LoginForm = reactive({
  username: '',
  password: '',
  code: '',
  captchaId: ''
});

const remember = ref(false);
const challenge = ref<Api.Auth.LoginChallenge>();
const factorCode = ref('');
let captchaRequest = 0;

const captcha: Api.Auth.Captcha = reactive({
  id: '',
  img: ''
});

const rules = computed<Record<keyof Api.Form.LoginForm, App.Global.FormRule[]>>(() => {
  return {
    username: [
      {
        required: true,
        message: '账号不能为空'
      }
    ],
    password: [
      {
        required: true,
        message: '密码不能为空'
      }
    ],
    code: [
      {
        required: true,
        message: '验证码不能为空'
      }
    ],
    captchaId: [
      {
        required: true,
        message: '验证码不能为空'
      }
    ]
  };
});

async function handleSubmit() {
  if (authStore.loginLoading) return;
  await validate();
  const credentials = challenge.value
    ? { secret: challenge.value.secret, factor: challenge.value.tfa_type, verificationCode: factorCode.value }
    : { ...model };
  const result = await authStore.login(credentials, remember.value);
  if (result.challenge) {
    challenge.value = result.challenge;
    factorCode.value = '';
    model.password = '';
    model.code = '';
  } else if (result.failed && !challenge.value) {
    await handleCaptcha();
  } else if (result.failed) {
    factorCode.value = '';
  }
}

async function handleCaptcha() {
  captchaRequest += 1;
  const generation = captchaRequest;
  model.code = '';
  model.captchaId = '';
  captcha.img = '';
  const { data } = await fetchCaptcha();
  if (generation === captchaRequest && data) {
    Object.assign(captcha, data);
    model.captchaId = data.id;
  }
}

function restartLogin() {
  challenge.value = undefined;
  factorCode.value = '';
  handleCaptcha();
}
onMounted(() => {
  handleCaptcha();
});
</script>

<template>
  <NForm ref="formRef" :model="model" :rules="rules" size="large" :show-label="false" @submit.prevent="handleSubmit">
    <NFormItem v-if="!challenge" path="username">
      <NInput v-model:value="model.username" :placeholder="$t('page.login.common.userNamePlaceholder')" />
    </NFormItem>
    <NFormItem v-if="!challenge" path="password">
      <NInput
        v-model:value="model.password"
        type="password"
        show-password-on="click"
        :placeholder="$t('page.login.common.passwordPlaceholder')"
      />
    </NFormItem>
    <NFormItem v-if="!challenge" path="code">
      <NInput v-model:value="model.code" :clearable="true" :placeholder="$t('page.login.common.codePlaceholder')" />
      <div class="pl-8px">
        <img width="152" height="40" class="cursor-pointer" :src="captcha.img" @click="handleCaptcha" />
      </div>
    </NFormItem>
    <NFormItem v-if="challenge">
      <NInput
        v-model:value="factorCode"
        :input-props="{ autocomplete: 'one-time-code' }"
        :placeholder="
          $t(
            challenge.tfa_type === 'email_check'
              ? 'dataMap.user.loginVerifyLabel.emailCheck'
              : 'dataMap.user.loginVerifyLabel.tfaCheck'
          )
        "
      />
    </NFormItem>
    <NSpace vertical :size="24">
      <div class="flex-y-center justify-between">
        <NCheckbox v-model:checked="remember">{{ $t('page.login.pwdLogin.rememberMe') }}</NCheckbox>
      </div>
      <NButton
        attr-type="submit"
        type="primary"
        size="large"
        round
        block
        :loading="authStore.loginLoading"
        :disabled="challenge ? !factorCode : !model.captchaId"
      >
        {{ $t('common.confirm') }}
      </NButton>
      <NButton v-if="challenge" text @click="restartLogin">{{ $t('common.cancel') }}</NButton>
    </NSpace>
  </NForm>
</template>

<style scoped></style>
