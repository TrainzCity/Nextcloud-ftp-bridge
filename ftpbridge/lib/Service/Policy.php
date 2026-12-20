<?php
declare(strict_types=1);

namespace OCA\FtpBridge\Service;

use OCP\IAppConfig;
use OCP\IConfig;
use OCP\IUserSession;

final class Policy {
    public const APP = 'ftpbridge';
    public const MODES = ['off', 'read', 'write'];
    private const DEFAULTS = [
        'mode' => 'off', 'host' => '', 'explicit' => 2121, 'implicit' => 2990, 'anonymous' => 0,
    ];

    public function __construct(
        private IAppConfig $config,
        private IConfig $preferences,
        private IUserSession $session,
    ) {}

    public function server(): array {
        return $this->config->getValueArray(self::APP, 'server', self::DEFAULTS) + self::DEFAULTS;
    }

    public function updateServer(string $mode, string $host, int $explicit, int $implicit, int $anonymous): bool {
        $host = trim($host);
        if (!in_array($mode, self::MODES, true)
            || ($host !== '' && !filter_var($host, FILTER_VALIDATE_DOMAIN, FILTER_FLAG_HOSTNAME)
                && !filter_var($host, FILTER_VALIDATE_IP))
            || min($explicit, $implicit, $anonymous) < 0 || max($explicit, $implicit, $anonymous) > 65535
            || ($anonymous !== 0 && in_array($anonymous, [$explicit, $implicit], true))
            || ($explicit === $implicit && $explicit !== 0)
            || ($mode !== 'off' && ($host === '' || !$explicit && !$implicit))) {
            return false;
        }
        $this->config->setValueArray(self::APP, 'server', compact('mode', 'host', 'explicit', 'implicit', 'anonymous'));
        return true;
    }

    private function uid(): string {
        return $this->session->getUser()->getUID();
    }

    public function updatePersonal(string $mode): bool {
        if (!in_array($mode, self::MODES, true)) {
            return false;
        }
        $this->preferences->setUserValue($this->uid(), self::APP, 'mode', $mode);
        return true;
    }

    public function personal(): array {
        $uid = $this->uid();
        $server = $this->server();
        $mode = $this->preferences->getUserValue($uid, self::APP, 'mode', 'off');
        // Unknown values must never enable a permission.
        $effective = self::MODES[min(
            (int)array_search($mode, self::MODES, true),
            (int)array_search($server['mode'], self::MODES, true),
        )];
        return compact('uid', 'server', 'mode', 'effective');
    }
}
