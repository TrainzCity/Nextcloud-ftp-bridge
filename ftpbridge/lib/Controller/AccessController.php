<?php
declare(strict_types=1);

namespace OCA\FtpBridge\Controller;

use OCA\FtpBridge\Service\Policy;
use OCP\AppFramework\Http;
use OCP\AppFramework\Http\Attribute\ApiRoute;
use OCP\AppFramework\Http\Attribute\NoAdminRequired;
use OCP\AppFramework\Http\Attribute\PublicPage;
use OCP\AppFramework\Http\DataResponse;
use OCP\AppFramework\OCSController;
use OCP\Authentication\Exceptions\InvalidTokenException;
use OCP\Authentication\Token\IProvider;
use OCP\Authentication\Token\IToken;
use OCP\IRequest;
use OCP\ISession;

final class AccessController extends OCSController {
    public function __construct(
        IRequest $request,
        private Policy $policy,
        private ISession $session,
        private IProvider $tokens,
    ) {
        parent::__construct(Policy::APP, $request);
    }

    #[ApiRoute(verb: 'GET', url: '/api/v1/admin')]
    public function admin(): DataResponse {
        return new DataResponse($this->policy->server());
    }

    #[ApiRoute(verb: 'PUT', url: '/api/v1/admin')]
    public function saveAdmin(string $mode, string $host, int $explicit, int $implicit, int $anonymous = 0): DataResponse {
        if (!$this->policy->updateServer($mode, $host, $explicit, $implicit, $anonymous)) {
            return new DataResponse([], Http::STATUS_BAD_REQUEST);
        }
        return $this->admin();
    }

    #[NoAdminRequired]
    #[ApiRoute(verb: 'GET', url: '/api/v1/personal')]
    public function personal(): DataResponse {
        return new DataResponse($this->policy->personal());
    }

    #[NoAdminRequired]
    #[ApiRoute(verb: 'PUT', url: '/api/v1/personal')]
    public function savePersonal(string $mode): DataResponse {
        if (!$this->policy->updatePersonal($mode)) {
            return new DataResponse([], Http::STATUS_BAD_REQUEST);
        }
        return $this->personal();
    }

    // A public switch only. The share token never enters the settings API.
    #[PublicPage]
    #[ApiRoute(verb: 'GET', url: '/api/v1/anonymous')]
    public function anonymous(): DataResponse {
        $server = $this->policy->server();
        if (!in_array($server['mode'], ['read', 'write'], true) || $server['anonymous'] <= 0) {
            return new DataResponse([], Http::STATUS_FORBIDDEN);
        }
        return new DataResponse(['mode' => 'read']);
    }

    #[NoAdminRequired]
    #[ApiRoute(verb: 'GET', url: '/api/v1/access')]
    public function access(string $tls): DataResponse {
        // Nextcloud sets app_password only after validating an app token.
        $password = $this->session->get('app_password');
        $state = $this->policy->personal();
        if (!is_string($password) || $password === '' || $state['effective'] === 'off'
            || !in_array($tls, ['explicit', 'implicit'], true) || !$state['server'][$tls]) {
            return new DataResponse([], Http::STATUS_FORBIDDEN);
        }
        try {
            $token = $this->tokens->getToken($password);
        } catch (InvalidTokenException) {
            return new DataResponse([], Http::STATUS_FORBIDDEN);
        }
        if ($token->getUID() !== $state['uid'] || !($token->getScopeAsArray()[IToken::SCOPE_FILESYSTEM] ?? false)) {
            return new DataResponse([], Http::STATUS_FORBIDDEN);
        }
        return new DataResponse(['uid' => $state['uid'], 'mode' => $state['effective']]);
    }
}
