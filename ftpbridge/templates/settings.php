<?php
declare(strict_types=1);

script('ftpbridge', 'settings');
style('ftpbridge', 'settings');
$admin = $_['role'] === 'admin';
$state = $_['state'];
$server = $admin ? $state : $state['server'];
$modes = [
    'off' => $l->t('Disabled'),
    'read' => $l->t('Read only'),
    'write' => $l->t('Read and write'),
];
$ports = ['explicit' => $l->t('Explicit TLS'), 'implicit' => $l->t('Implicit TLS')];
?>
<section class="section ftpbridge" data-role="<?php p($_['role']); ?>">
    <h2>FTP Bridge</h2>
    <?php if ($admin): ?>
        <p class="settings-hint"><?php p($l->t('Set the maximum access for all users. Each user must also enable FTPS in personal security settings.')); ?></p>
    <?php else: ?>
        <p class="settings-hint"><?php p($l->t('Connect in passive mode using your Nextcloud login and an app password created under Devices & sessions.')); ?></p>
        <dl>
            <dt><?php p($l->t('Server access')); ?></dt>
            <dd><?php p($modes[$server['mode']]); ?></dd>
            <?php if ($server['host'] !== ''): ?>
                <dt><?php p($l->t('Host')); ?></dt><dd><?php p($server['host']); ?></dd>
                <?php foreach ($ports as $key => $label): if ($server[$key]): ?>
                    <dt><?php p($label); ?></dt><dd><?php p($server[$key]); ?></dd>
                <?php endif; endforeach; ?>
                <?php if ($server['anonymous'] && $server['mode'] !== 'off'): ?>
                    <dt><?php p($l->t('Anonymous FTP (no TLS)')); ?></dt><dd><?php p($server['anonymous']); ?></dd>
                <?php endif; ?>
            <?php endif; ?>
            <dt><?php p($l->t('Effective access')); ?></dt>
            <dd><strong data-effective><?php p($modes[$state['effective']]); ?></strong></dd>
        </dl>
    <?php endif; ?>
    <form>
        <label><?php p($admin ? $l->t('Server access') : $l->t('My access')); ?>
            <select name="mode">
                <?php foreach ($modes as $key => $label): ?>
                    <option value="<?php p($key); ?>" <?php if ($state['mode'] === $key) { print_unescaped('selected'); } ?>><?php p($label); ?></option>
                <?php endforeach; ?>
            </select>
        </label>
        <?php if ($admin): ?>
            <label><?php p($l->t('Host')); ?>
                <input type="text" name="host" maxlength="253" placeholder="ftp.example.org" value="<?php p($server['host']); ?>">
            </label>
            <div class="ftpbridge-ports">
                <?php foreach ($ports as $key => $label): ?>
                    <label><?php p($label); ?>
                        <input type="number" required name="<?php p($key); ?>" min="0" max="65535" value="<?php p($server[$key]); ?>">
                    </label>
                <?php endforeach; ?>
            </div>
            <p class="settings-hint"><?php p($l->t('Enter the public ports of the gateway. Zero disables access for that TLS mode. Configure listening ports and certificates on the gateway itself.')); ?></p>
            <label><?php p($l->t('Anonymous FTP (no TLS)')); ?>
                <input type="number" required name="anonymous" min="0" max="65535" value="<?php p($server['anonymous']); ?>">
            </label>
            <p class="settings-hint"><?php p($l->t('Zero disables anonymous access. A separate port allows anyone to read the public folder configured on the gateway. File names and contents travel unencrypted. Never send passwords or 2FA codes on this port.')); ?></p>
        <?php endif; ?>
        <div><button type="submit" class="primary"><?php p($l->t('Save')); ?></button>
        <span role="status" aria-live="polite" data-saved="<?php p($l->t('Saved')); ?>" data-error="<?php p($l->t('Could not save. Check the settings and try again.')); ?>"></span></div>
    </form>
</section>
